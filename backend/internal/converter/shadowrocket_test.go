package converter

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func parseShadowrocketYAML(t *testing.T, raw []byte) []map[string]interface{} {
	t.Helper()
	var doc map[string]interface{}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal yaml: %v\n%s", err, raw)
	}
	if _, hasGroups := doc["proxy-groups"]; hasGroups {
		t.Fatalf("shadowrocket YAML must not include proxy-groups:\n%s", raw)
	}
	if _, hasRules := doc["rules"]; hasRules {
		t.Fatalf("shadowrocket YAML must not include rules:\n%s", raw)
	}
	pl, ok := doc["proxies"].([]interface{})
	if !ok {
		t.Fatalf("missing proxies list:\n%s", raw)
	}
	out := make([]map[string]interface{}, 0, len(pl))
	for _, item := range pl {
		m, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("proxy item is not a map: %#v", item)
		}
		out = append(out, m)
	}
	return out
}

func TestShadowrocketYAMLAllProtocolsAndTransforms(t *testing.T) {
	input := []map[string]interface{}{
		{
			"name": "vless-reality", "type": "vless", "server": "vl.example.com", "port": 443,
			"uuid": "11111111-1111-1111-1111-111111111111", "tls": true, "sni": "www.apple.com",
			"flow": "xtls-rprx-vision", "client-fingerprint": "chrome",
			"reality-opts": map[string]interface{}{"public-key": "PUBKEY", "short-id": "abcd"},
			"ecn":          true, "subName": "drop-me", "_internal": "drop-me",
		},
		{
			"name": "vmess-ws", "type": "vmess", "server": "vm.example.com", "port": 443,
			"uuid": "22222222-2222-2222-2222-222222222222", "alterId": 64, "aead": true,
			"cipher": "chacha20-ietf-poly1305", "tls": true, "sni": "cdn.example.com",
			"network": "ws", "ws-opts": map[string]interface{}{"path": "/ws?ed=2048&foo=bar"},
		},
		{
			"name": "trojan-tls", "type": "trojan", "server": "tr.example.com", "port": 443,
			"password": "secret", "tls": true, "sni": "tr.example.com",
			"tls-fingerprint": "sha256:abc", "underlying-proxy": "relay-1",
		},
		{
			"name": "tuic-v5", "type": "tuic", "server": "tu.example.com", "port": 443,
			"uuid": "33333333-3333-3333-3333-333333333333", "password": "pw",
			"tls": true, "alpn": "h3", "tfo": true,
		},
		{
			"name": "hy1", "type": "hysteria", "server": "h1.example.com", "port": 443,
			"auth_str": "legacy-auth", "tls": true, "alpn": "h3", "tfo": true,
		},
		{
			"name": "hy2", "type": "hysteria2", "server": "h2.example.com", "port": 443,
			"password": "pw", "tls": true, "alpn": "h3", "tfo": true,
		},
		{
			"name": "wg", "type": "wireguard", "server": "wg.example.com", "port": 51820,
			"ip": "10.0.0.2", "ipv6": "fd00::2", "private-key": "priv", "public-key": "pub",
			"persistent-keepalive": 25, "pre-shared-key": "psk",
		},
		{
			"name": "snell-v2", "type": "snell", "server": "sn.example.com", "port": 4000,
			"psk": "snell-psk", "version": 2, "udp": true,
		},
		{
			"name": "snell-stls", "type": "snell", "server": "sn2.example.com", "port": 4001,
			"psk": "snell-psk", "version": 4, "plugin": "shadow-tls",
			"plugin-opts": map[string]interface{}{"host": "cdn.example.com", "password": "stpw", "version": 3, "alpn": []string{"h2"}},
		},
		{
			"name": "ss-tls", "type": "ss", "server": "ss.example.com", "port": 443,
			"cipher": "aes-128-gcm", "password": "pw", "tls": true, "sni": "ss.example.com",
		},
		{
			"name": "anytls-1", "type": "anytls", "server": "at.example.com", "port": 443,
			"password": "pw", "tls": true, "reuse": false,
		},
		{
			"name": "naive-https", "type": "naive", "server": "nv.example.com", "port": 443,
			"username": "alice", "password": "secret", "sni": "nv.example.com", "tls": true,
			"ca": "-----BEGIN CERTIFICATE-----\nTEST\n-----END CERTIFICATE-----\n",
		},
		{
			"name": "sudoku-1", "type": "sudoku", "server": "sd.example.com", "port": 443,
			"key": "pubkey123", "aead-method": "chacha20-poly1305", "http-mask": true,
			"http-mask-mode": "auto",
		},
		{
			"name": "trusttunnel-1", "type": "trusttunnel", "server": "tt.example.com", "port": 443,
			"username": "alice", "password": "secret", "sni": "tt.example.com", "tls": true,
			"skip-cert-verify": true,
		},
		{
			"name": "mieru-1", "type": "mieru", "server": "mr.example.com", "port": 8443,
			"username": "alice", "password": "secret", "transport": "TCP",
		},
		{
			"name": "vless-reality", "type": "vless", "server": "vl2.example.com", "port": 443,
			"uuid": "44444444-4444-4444-4444-444444444444", "tls": true,
		},
		{
			"name": "sq-keep", "type": "shadowquic", "server": "sq.example.com", "port": 443,
			"username": "squ", "password": "sqp", "sni": "www.microsoft.com", "servername": "www.microsoft.com",
			"alpn": []interface{}{"h3"}, "congestion-controller": "cubic", "udp": true,
		},
		{"name": "ts-drop", "type": "tsubasa", "server": "ts.example.com", "port": 443},
	}

	raw, err := buildShadowrocketYAML(input, nil)
	if err != nil {
		t.Fatalf("buildShadowrocketYAML error: %v", err)
	}
	proxies := parseShadowrocketYAML(t, raw)
	if len(proxies) != 17 {
		t.Fatalf("got %d proxies, want 17 (tsubasa filtered, shadowquic kept)", len(proxies))
	}

	byName := map[string]map[string]interface{}{}
	for _, p := range proxies {
		byName[srMapStr(p, "name")] = p
	}

	vl := byName["vless-reality"]
	if vl["servername"] != "www.apple.com" || vl["sni"] != nil {
		t.Fatalf("vless servername/sni transform wrong: %#v", vl)
	}
	if _, ok := vl["ecn"]; ok {
		t.Fatalf("ecn must be stripped: %#v", vl)
	}
	if _, ok := vl["subName"]; ok || vl["_internal"] != nil {
		t.Fatalf("metadata must be stripped: %#v", vl)
	}
	if byName["vless-reality-2"] == nil {
		t.Fatalf("duplicate name not deduplicated to vless-reality-2")
	}

	vm := byName["vmess-ws"]
	if vm["alterId"] != 0 || vm["aead"] != nil || vm["cipher"] != "chacha20-poly1305" || vm["servername"] != "cdn.example.com" {
		t.Fatalf("vmess transform wrong: %#v", vm)
	}
	wso, _ := vm["ws-opts"].(map[string]interface{})
	if wso["path"] != "/ws?foo=bar" || wso["max-early-data"] != 2048 || wso["early-data-header-name"] != "Sec-WebSocket-Protocol" {
		t.Fatalf("ws early-data transform wrong: %#v", wso)
	}

	tr := byName["trojan-tls"]
	if _, hasTLS := tr["tls"]; hasTLS {
		t.Fatalf("trojan tls must be deleted: %#v", tr)
	}
	if tr["fingerprint"] != "sha256:abc" || tr["dialer-proxy"] != "relay-1" {
		t.Fatalf("trojan rename wrong: %#v", tr)
	}

	tu := byName["tuic-v5"]
	if _, hasTLS := tu["tls"]; hasTLS || tu["version"] != 5 || tu["fast-open"] != true {
		t.Fatalf("tuic transform wrong: %#v", tu)
	}
	if !reflect.DeepEqual(tu["alpn"], []interface{}{"h3"}) {
		t.Fatalf("tuic alpn not wrapped in slice: %#v", tu["alpn"])
	}

	h1 := byName["hy1"]
	if h1["auth-str"] != "legacy-auth" || h1["fast-open"] != true {
		t.Fatalf("hy1 transform wrong: %#v", h1)
	}
	h2 := byName["hy2"]
	if _, hasTLS := h2["tls"]; hasTLS || h2["fast-open"] != true {
		t.Fatalf("hy2 transform wrong: %#v", h2)
	}

	wg := byName["wg"]
	if wg["ip"] != "10.0.0.2/32" || wg["ipv6"] != "fd00::2/128" || wg["keepalive"] != 25 || wg["preshared-key"] != "psk" {
		t.Fatalf("wireguard transform wrong: %#v", wg)
	}

	sn2 := byName["snell-v2"]
	if _, hasUDP := sn2["udp"]; hasUDP {
		t.Fatalf("snell v2 must drop udp: %#v", sn2)
	}
	sns := byName["snell-stls"]
	oo, _ := sns["obfs-opts"].(map[string]interface{})
	if sns["plugin"] != nil || oo["mode"] != "shadow-tls" || oo["host"] != "cdn.example.com" {
		t.Fatalf("snell shadow-tls transform wrong: %#v", sns)
	}

	ss := byName["ss-tls"]
	if ss["servername"] != "ss.example.com" || ss["sni"] != "ss.example.com" {
		t.Fatalf("ss-over-tls transform wrong: %#v", ss)
	}

	at := byName["anytls-1"]
	if at["disable-reuse"] != true || at["reuse"] != nil || at["tls"] != nil {
		t.Fatalf("anytls transform wrong: %#v", at)
	}

	nv := byName["naive-https"]
	if nv == nil || nv["type"] != "naive" || nv["username"] != "alice" || nv["sni"] != "nv.example.com" || nv["ca"] == nil {
		t.Fatalf("naive proxy wrong: %#v", nv)
	}
	if _, hasTLS := nv["tls"]; hasTLS {
		t.Fatalf("naive tls must be deleted (shadowrocket.js:267): %#v", nv)
	}

	sd := byName["sudoku-1"]
	if sd == nil || sd["type"] != "sudoku" || sd["key"] != "pubkey123" || sd["aead-method"] != "chacha20-poly1305" || sd["http-mask-mode"] != "auto" {
		t.Fatalf("sudoku proxy wrong: %#v", sd)
	}

	tt := byName["trusttunnel-1"]
	if tt == nil || tt["type"] != "trusttunnel" || tt["username"] != "alice" || tt["password"] != "secret" || tt["sni"] != "tt.example.com" {
		t.Fatalf("trusttunnel proxy wrong: %#v", tt)
	}
	if _, hasTLS := tt["tls"]; hasTLS {
		t.Fatalf("trusttunnel tls must be deleted (shadowrocket.js:266): %#v", tt)
	}

	// ShadowQUIC is kept and emitted unchanged in the Mihomo field form that
	// the default Clash/Mihomo subscription delivers (real-device Shadowrocket
	// test, 2027-01-01).
	sq := byName["sq-keep"]
	if sq == nil {
		t.Fatalf("shadowquic proxy missing: %#v", byName)
	}
	want := map[string]interface{}{
		"name": "sq-keep", "type": "shadowquic", "server": "sq.example.com", "port": 443,
		"username": "squ", "password": "sqp", "sni": "www.microsoft.com", "servername": "www.microsoft.com",
		"congestion-controller": "cubic", "udp": true,
	}
	for k, v := range want {
		if fmt.Sprint(sq[k]) != fmt.Sprint(v) {
			t.Fatalf("shadowquic field %q = %#v, want %#v (proxy %#v)", k, sq[k], v, sq)
		}
	}
	if alpn, ok := sq["alpn"].([]interface{}); !ok || len(alpn) != 1 || alpn[0] != "h3" {
		t.Fatalf("shadowquic alpn changed: %#v", sq["alpn"])
	}
	if len(sq) != len(want)+1 {
		t.Fatalf("shadowquic gained or lost fields: %#v", sq)
	}
	if byName["ts-drop"] != nil {
		t.Fatalf("tsubasa must stay filtered")
	}
}

func TestShadowrocketYAMLExclusionsReturnError(t *testing.T) {
	cases := []struct {
		name  string
		proxy map[string]interface{}
		want  string
	}{
		{
			name:  "tsubasa",
			proxy: map[string]interface{}{"name": "TS", "type": "tsubasa", "server": "ts.example.com", "port": 443},
			want:  "tsubasa",
		},
		{
			name:  "snell-v7",
			proxy: map[string]interface{}{"name": "SN7", "type": "snell", "server": "sn.example.com", "port": 443, "version": 7},
			want:  "snell version 7",
		},
		{
			name: "snell-shadowtls-obfs-conflict",
			proxy: map[string]interface{}{
				"name": "SNC", "type": "snell", "server": "sn.example.com", "port": 443,
				"version": 4, "plugin": "shadow-tls",
				"obfs-opts": map[string]interface{}{"mode": "http", "host": "cdn.example.com"},
			},
			want: "shadow-tls with obfs",
		},
		{
			name: "ss-v2ray-plugin-unsupported-mode",
			proxy: map[string]interface{}{
				"name": "SSV", "type": "ss", "server": "ss.example.com", "port": 443,
				"plugin": "v2ray-plugin", "plugin-opts": map[string]interface{}{"mode": "unknown"},
			},
			want: "v2ray-plugin mode",
		},
	}
	_, err := buildShadowrocketYAML([]map[string]interface{}{
		{"name": "HYW", "type": "hysteria2", "server": "hy2.example.com", "port": 443, "password": "pw", "obfs": "webrtc", "obfs-password": "opw"},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "obfs webrtc") {
		t.Fatalf("webrtc hysteria2 must be skipped for Shadowrocket, err=%v", err)
	}
	kept, err := buildShadowrocketYAML([]map[string]interface{}{
		{"name": "HYW", "type": "hysteria2", "server": "hy2.example.com", "port": 443, "password": "pw", "obfs": "webrtc", "obfs-password": "opw"},
		{"name": "HYS", "type": "hysteria2", "server": "hy2.example.com", "port": 443, "password": "pw", "obfs": "salamander", "obfs-password": "opw"},
	}, nil)
	if err != nil {
		t.Fatalf("salamander hysteria2 must stay exportable: %v", err)
	}
	if got := parseShadowrocketYAML(t, kept); len(got) != 1 || got[0]["name"] != "HYS" {
		t.Fatalf("expected only the salamander node, got %#v", got)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildShadowrocketYAML([]map[string]interface{}{tc.proxy}, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}
