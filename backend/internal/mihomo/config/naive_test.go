package config

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestNaiveListenerRegisteredWithDocumentedFields(t *testing.T) {
	if !IsMihomoListenerProtocol("naive") {
		t.Fatal("naive must be in MihomoListenerProtocols")
	}
	schema, ok := GetMihomoListenerSchema("naive")
	if !ok {
		t.Fatal("naive schema is not registered")
	}
	for _, field := range []string{
		"users", "network", "certificate", "private-key",
		"client-auth-type", "client-auth-cert", "ech-key",
		"congestion-controller", "cwnd", "bbr-profile",
	} {
		if _, ok := schema.Fields[field]; !ok {
			t.Errorf("naive schema is missing documented field %q", field)
		}
	}
}

func TestValidateNaiveListenerConfigAcceptsDocumentedExample(t *testing.T) {
	raw := `{
		"users": [{"username": "alice", "password": "change-me"}],
		"network": ["tcp", "udp"],
		"certificate": "CERT",
		"private-key": "KEY",
		"client-auth-type": "require-and-verify",
		"client-auth-cert": "CLIENT-CERT",
		"ech-key": "ECH",
		"congestion-controller": "bbr_meta_v2",
		"cwnd": 32,
		"bbr-profile": "aggressive"
	}`
	if err := ValidateListenerConfig("naive", raw); err != nil {
		t.Fatalf("documented naive config rejected: %v", err)
	}
}

func TestValidateNaiveListenerConfigRules(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"missing users", `{"network":["tcp"]}`, "at least one user"},
		{"empty users", `{"users":[],"network":["tcp"]}`, "at least one user"},
		{"user missing password", `{"users":[{"username":"alice"}],"network":["tcp"]}`, "requires password"},
		{"bad network", `{"users":[{"username":"alice","password":"p"}],"network":["quic"]}`, "tcp or udp"},
		{"udp without cert", `{"users":[{"username":"alice","password":"p"}],"network":["tcp","udp"]}`, "requires certificate and private-key"},
		{"cert without key", `{"users":[{"username":"alice","password":"p"}],"network":["udp"],"certificate":"C"}`, "together"},
		{"bad client auth type", `{"users":[{"username":"alice","password":"p"}],"network":["tcp"],"client-auth-type":"none"}`, "client-auth-type"},
		{"verify-if-given without cert", `{"users":[{"username":"alice","password":"p"}],"network":["tcp"],"client-auth-type":"verify-if-given"}`, "client-auth-cert is required"},
		{"bad congestion controller", `{"users":[{"username":"alice","password":"p"}],"network":["tcp"],"congestion-controller":"reno"}`, "congestion-controller"},
		{"fractional cwnd", `{"users":[{"username":"alice","password":"p"}],"network":["tcp"],"cwnd":1.5}`, "integer"},
		{"negative cwnd", `{"users":[{"username":"alice","password":"p"}],"network":["tcp"],"cwnd":-1}`, "non-negative"},
		{"bad bbr profile", `{"users":[{"username":"alice","password":"p"}],"network":["tcp"],"bbr-profile":"fast"}`, "bbr-profile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateListenerConfig("naive", tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateListenerConfig(%s) = %v, want error containing %q", tc.raw, err, tc.want)
			}
		})
	}
}

func TestValidateNaiveTcpOnlyAllowsPlaintextWithoutCertificate(t *testing.T) {
	raw := `{"users":[{"username":"alice","password":"p"}],"network":["tcp"]}`
	if err := ValidateListenerConfig("naive", raw); err != nil {
		t.Fatalf("tcp-only naive without certificate must be accepted for plaintext HTTP/1.1: %v", err)
	}
}

func TestGenerateListenersNaiveEmitsDocumentedShape(t *testing.T) {
	listeners := []models.Listener{{
		BaseModel:   models.BaseModel{ID: 7},
		Name:        "naive-in-1",
		Protocol:    "naive",
		Type:        "naive",
		Port:        "10823",
		Listen:      "0.0.0.0",
		BindAddress: "0.0.0.0",
		Enabled:     true,
		Config: `{
			"network":["tcp","udp"],
			"certificate":"CERT",
			"private-key":"KEY",
			"congestion-controller":"bbr",
			"cwnd":32,
			"bbr-profile":"standard",
			"users":[{"username":"embedded","password":"x"}]
		}`,
	}}
	result, err := generateListeners(nil, listeners, map[uint][]Credential{
		7: {{Username: "alice", Password: "secret"}},
	})
	if err != nil {
		t.Fatalf("generateListeners failed: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected one listener, got %d", len(result))
	}
	l := result[0]
	if l["type"] != "naive" || l["port"] != 10823 || l["listen"] != "0.0.0.0" {
		t.Fatalf("unexpected base fields: %#v", l)
	}
	nets, ok := l["network"].([]string)
	if !ok || len(nets) != 2 || nets[0] != "tcp" || nets[1] != "udp" {
		t.Fatalf("network must be emitted as [tcp udp], got %#v", l["network"])
	}
	users, ok := l["users"].([]map[string]interface{})
	if !ok || len(users) != 1 || users[0]["username"] != "alice" || users[0]["password"] != "secret" {
		t.Fatalf("bound panel user was not injected: %#v", l["users"])
	}
	if l["certificate"] != "CERT" || l["private-key"] != "KEY" {
		t.Fatalf("certificate pair lost: %#v", l)
	}
	if l["congestion-controller"] != "bbr" || l["bbr-profile"] != "standard" {
		t.Fatalf("QUIC options lost: %#v", l)
	}
	if _, ok := l["udp"]; ok {
		t.Fatal("naive listener must not emit legacy udp flag")
	}
	if _, ok := l["tls"]; ok {
		t.Fatal("naive listener must not emit nested tls flag")
	}
}
