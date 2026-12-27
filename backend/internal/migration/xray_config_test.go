package migration

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const sampleXrayConfig = `{
  "inbounds": [
    {
      "tag": "vless-in",
      "listen": "0.0.0.0",
      "port": 443,
      "protocol": "vless",
      "settings": {
        "clients": [
          {"id": "b831381d-6324-4d53-ad4f-8cda48b30811", "email": "alice@example.com"}
        ]
      },
      "streamSettings": {"network": "tcp", "security": "tls", "tlsSettings": {"serverName": "example.com"}}
    }
  ],
  "outbounds": [
    {
      "tag": "proxy-us",
      "protocol": "vless",
      "settings": {
        "vnext": [{"address": "us.example.net", "port": 443, "users": [{"id": "11111111-1111-4111-8111-111111111111"}]}]
      },
      "streamSettings": {"network": "ws", "security": "tls", "wsSettings": {"path": "/ws", "host": "cdn.example.net"}, "tlsSettings": {"serverName": "cdn.example.net"}}
    },
    {
      "tag": "ss-jp",
      "protocol": "shadowsocks",
      "settings": {"servers": [{"address": "jp.example.net", "port": 8388, "method": "aes-256-gcm", "password": "secret"}]}
    },
    {"tag": "direct", "protocol": "freedom", "settings": {}},
    {"tag": "blocked", "protocol": "blackhole", "settings": {}}
  ],
  "routing": {
    "domainStrategy": "AsIs",
    "balancers": [
      {"tag": "proxy-select", "selector": ["proxy-"], "strategy": {"type": "roundRobin"}},
      {"tag": "lb", "selector": ["proxy-"], "strategy": {"type": "leastPing"}}
    ],
    "rules": [
      {"type": "field", "domain": ["domain:example.org", "geosite:category-ads"], "outboundTag": "proxy-select"},
      {"type": "field", "ip": ["geoip:cn"], "port": "443", "outboundTag": "direct"},
      {"type": "field", "domain": ["full:blocked.example"], "outboundTag": "blocked"},
      {"type": "field", "balancerTag": "lb", "domain": ["keyword:lb-test"]}
    ]
  }
}`

func TestParseXrayConfigSnapshot(t *testing.T) {
	snap, err := Parse(bytes.NewReader([]byte(sampleXrayConfig)))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if snap.Source != SourceXray {
		t.Fatalf("source = %q, want xray", snap.Source)
	}
	if len(snap.Users) != 1 || len(snap.Nodes) != 1 || len(snap.Bindings) != 1 {
		t.Fatalf("users=%d nodes=%d bindings=%d", len(snap.Users), len(snap.Nodes), len(snap.Bindings))
	}
	// 2 proxies (vless + ss) + 2 balancer groups (proxy-select, lb).
	if len(snap.Outbounds) != 4 {
		t.Fatalf("outbounds = %d, want 4: %+v", len(snap.Outbounds), snap.Outbounds)
	}
	for _, ob := range snap.Outbounds {
		if ob.Name == "proxy-us" {
			var m map[string]interface{}
			if err := json.Unmarshal([]byte(ob.Config), &m); err != nil {
				t.Fatalf("proxy config json: %v", err)
			}
			if m["server"] != "us.example.net" || m["port"] != float64(443) || m["uuid"] != "11111111-1111-4111-8111-111111111111" {
				t.Fatalf("bad translated vless proxy: %v", m)
			}
			ws, ok := m["ws-opts"].(map[string]interface{})
			if !ok || ws["path"] != "/ws" || m["network"] != "ws" {
				t.Fatalf("ws-opts missing or wrong: %v", m)
			}
		}
	}
	groupTypes := map[string]string{}
	for _, ob := range snap.Outbounds {
		if ob.Kind == "group" {
			groupTypes[ob.Name] = ob.Type
		}
	}
	if groupTypes["lb"] != "url-test" || groupTypes["proxy-select"] != "load-balance" {
		t.Fatalf("balancer strategy mapping wrong: %v", groupTypes)
	}
	joined := strings.Join(snap.Routing, "\n")
	for _, want := range []string{
		"DOMAIN-SUFFIX,example.org,proxy-select",
		"GEOSITE,CATEGORY-ADS,proxy-select",
		"AND,((GEOIP,CN),(DST-PORT,443)),DIRECT",
		"DOMAIN,blocked.example,REJECT",
		"DOMAIN-KEYWORD,lb-test,lb",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing rule %q in:\n%s", want, joined)
		}
	}
	if !strings.Contains(strings.Join(snap.ConversionLog, "\n"), "SKIP outbound \"direct\"") {
		t.Fatalf("expected freedom outbound to be reported skipped")
	}
}

func TestParseRejectsJunkJSON(t *testing.T) {
	if _, err := Parse(bytes.NewReader([]byte(`{"foo": "bar"}`))); err == nil {
		t.Fatal("unrelated JSON must be rejected")
	}
}

func TestVmessOutboundDefaultsAlterID(t *testing.T) {
	raw := `{"outbounds":[{"tag":"vm","protocol":"vmess","settings":{"vnext":[{"address":"vm.example.com","port":443,"users":[{"id":"11111111-1111-4111-8111-111111111111","security":"zero"}]}]}}]}`
	snap, err := Parse(bytes.NewReader([]byte(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Outbounds) != 1 {
		t.Fatalf("outbounds = %d, want 1", len(snap.Outbounds))
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(snap.Outbounds[0].Config), &m); err != nil {
		t.Fatal(err)
	}
	if aid, ok := m["alterId"]; !ok || aid != float64(0) {
		t.Fatalf("alterId = %v (%v), want explicit 0", aid, ok)
	}
	if m["cipher"] != "none" {
		t.Fatalf("cipher = %v, want none (from Xray zero)", m["cipher"])
	}
}
