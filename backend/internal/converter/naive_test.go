package converter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func naiveListenerConfig(t *testing.T, cfg map[string]interface{}) string {
	t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestNaiveListenerToProxiesUsesDocumentedClientFields(t *testing.T) {
	certPEM, keyPEM, err := certutil.GenerateSelfSigned("example.com")
	if err != nil {
		t.Fatal(err)
	}
	l := models.Listener{
		Name:     "naive-in-1",
		Protocol: "naive",
		Port:     "443",
		Enabled:  true,
		Config: naiveListenerConfig(t, map[string]interface{}{
			"network":               []string{"tcp", "udp"},
			"certificate":           certPEM,
			"private-key":           keyPEM,
			"congestion-controller": "bbr",
			"cwnd":                  32,
		}),
	}
	proxies, err := listenerToProxies(l, "example.com", []user.Credential{{Username: "alice", Password: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 1 {
		t.Fatalf("expected 1 proxy, got %d", len(proxies))
	}
	p := proxies[0]
	if p["type"] != "naive" || p["server"] != "example.com" || p["port"] != 443 {
		t.Fatalf("unexpected base proxy: %#v", p)
	}
	if p["username"] != "alice" || p["password"] != "secret" {
		t.Fatalf("credentials not exported: %#v", p)
	}
	if p["sni"] != "example.com" {
		t.Fatalf("expected sni example.com, got %#v", p["sni"])
	}
	if _, ok := p["ca"].(string); !ok || !strings.Contains(p["ca"].(string), "BEGIN CERTIFICATE") {
		t.Fatalf("self-signed certificate should be exported as documented ca field: %#v", p["ca"])
	}
	if _, ok := p["protocol"]; ok {
		t.Fatalf("protocol https is the default and should be omitted, got %#v", p["protocol"])
	}
	for _, undocumented := range []string{"servername", "skip-cert-verify", "client-fingerprint", "alpn", "tls", "udp"} {
		if _, ok := p[undocumented]; ok {
			t.Errorf("naive client YAML must not carry undocumented field %q: %#v", undocumented, p)
		}
	}
}

func TestNaiveListenerToProxiesSelectsPlaintextAndQUIC(t *testing.T) {
	tcpOnly := models.Listener{
		Name:     "naive-plain",
		Protocol: "naive",
		Port:     "10823",
		Enabled:  true,
		Config:   naiveListenerConfig(t, map[string]interface{}{"network": []string{"tcp"}}),
	}
	proxies, err := listenerToProxies(tcpOnly, "example.com", []user.Credential{{Username: "alice", Password: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if proxies[0]["protocol"] != "http" {
		t.Fatalf("tcp-only listener without certificate should export protocol: http, got %#v", proxies[0]["protocol"])
	}
	if _, ok := proxies[0]["ca"]; ok {
		t.Fatal("plaintext naive export must not carry ca")
	}

	certPEM, keyPEM, err := certutil.GenerateSelfSigned("example.com")
	if err != nil {
		t.Fatal(err)
	}
	udpOnly := models.Listener{
		Name:     "naive-quic",
		Protocol: "naive",
		Port:     "10823",
		Enabled:  true,
		Config: naiveListenerConfig(t, map[string]interface{}{
			"network":     []string{"udp"},
			"certificate": certPEM,
			"private-key": keyPEM,
		}),
	}
	proxies, err = listenerToProxies(udpOnly, "example.com", []user.Credential{{Username: "alice", Password: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if proxies[0]["protocol"] != "quic" {
		t.Fatalf("udp-only listener should export protocol: quic, got %#v", proxies[0]["protocol"])
	}
}
