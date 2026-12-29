package converter

import (
	"encoding/json"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func TestTsubasaListenerToProxiesUsesDocumentedFields(t *testing.T) {
	raw, err := json.Marshal(map[string]interface{}{
		"password":     "shared-secret",
		"mtu":          1452,
		"policy":       "auto",
		"max-rate":     "100M",
		"conn-window":  "64M",
		"obfs-prefix":  "tls",
		"fec":          false,
		"look-site":    "auto",
		"certificate":  "stale.pem",
		"private-key":  "stale.key",
	})
	if err != nil {
		t.Fatal(err)
	}
	l := models.Listener{
		Name:     "tsubasa-in-1",
		Protocol: "tsubasa",
		Port:     "15300",
		UDP:      true,
		Enabled:  true,
		Config:   string(raw),
	}
	proxies, err := listenerToProxies(l, "example.com", []user.Credential{{Username: "alice", Password: "client-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 1 {
		t.Fatalf("expected 1 proxy, got %d", len(proxies))
	}
	p := proxies[0]
	if p["type"] != "tsubasa" || p["server"] != "example.com" || p["port"] != 15300 {
		t.Fatalf("unexpected base proxy: %#v", p)
	}
	if p["password"] != "client-secret" || p["udp"] != true {
		t.Fatalf("expected bound user password and udp=true: %#v", p)
	}
	if p["obfs"] != true || p["obfs-prefix"] != "tls" {
		t.Fatalf("obfs-prefix on the listener requires obfs: true on the client: %#v", p)
	}
	for _, key := range []string{"mtu", "policy", "max-rate", "conn-window", "obfs-prefix"} {
		if p[key] == nil {
			t.Errorf("missing documented shared field %q: %#v", key, p)
		}
	}
	for _, forbidden := range []string{"look-site", "certificate", "private-key", "tls", "sni", "alpn", "idle"} {
		if _, exists := p[forbidden]; exists {
			t.Errorf("Tsubasa client export must not carry %q: %#v", forbidden, p)
		}
	}
}

func TestTsubasaListenerToProxiesFallsBackToSharedPassword(t *testing.T) {
	raw, _ := json.Marshal(map[string]interface{}{"password": "shared-secret", "mtu": 1452})
	l := models.Listener{
		Name:     "tsubasa-shared",
		Protocol: "tsubasa",
		Port:     "15300",
		UDP:      true,
		Enabled:  true,
		Config:   string(raw),
	}
	proxies, err := listenerToProxies(l, "example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 1 || proxies[0]["password"] != "shared-secret" {
		t.Fatalf("expected shared password export, got %#v", proxies)
	}
}
