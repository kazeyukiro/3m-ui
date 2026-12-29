package config

import (
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestTsubasaSchemaAllowsDocumentedFieldsOnly(t *testing.T) {
	schema, ok := GetMihomoListenerSchema("tsubasa")
	if !ok {
		t.Fatal("tsubasa listener schema missing")
	}
	for _, key := range []string{
		"password", "users", "refuse", "peers", "idle", "window", "policy",
		"conn-window", "stream-window", "stream-send-buffer", "max-rate",
		"tail-repair", "reorder", "reorder-hold", "reorder-depth",
		"fec-gen", "fec-min", "fec-max", "fec-flush", "fec-adapt", "fec-target",
		"mtu", "fec", "harq", "cc", "obfs-prefix", "look-site",
	} {
		if _, ok := schema.Fields[key]; !ok {
			t.Errorf("missing documented field %q", key)
		}
	}
	for _, forbidden := range []string{"certificate", "private-key", "alpn", "network"} {
		if _, ok := schema.Fields[forbidden]; ok {
			t.Errorf("tsubasa listener schema must not allow %q", forbidden)
		}
	}
	if !IsMihomoListenerProtocol("tsubasa") {
		t.Fatal("tsubasa missing from MihomoListenerProtocols")
	}
	if ListenerSupportsTLS("tsubasa") || ListenerSupportsCertificate("tsubasa") {
		t.Fatal("tsubasa has no TLS certificate fields")
	}
}

func TestValidateTsubasaListenerConfig(t *testing.T) {
	valid := map[string]interface{}{
		"password":    "shared-secret",
		"users":       map[string]interface{}{"alice": "alice-secret"},
		"mtu":         1452,
		"policy":      "auto",
		"window":      "340-560",
		"conn-window": "64M",
		"max-rate":    "100M",
		"idle":        "2m",
		"fec":         false,
		"fec-gen":     16,
		"fec-min":     0,
		"fec-max":     16,
		"fec-target":  0.001,
		"obfs-prefix": "tls",
		"look-site":   "auto",
		"peers": []interface{}{
			map[string]interface{}{"username": "carol", "password": "carol-new"},
			map[string]interface{}{"username": "carol", "password": "carol-old", "refuse": "rotated"},
		},
		"refuse": map[string]interface{}{"bob": "disabled"},
	}
	if err := ValidateTsubasaListenerConfig(valid); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(map[string]interface{})
	}{
		{"no credentials", func(c map[string]interface{}) { delete(c, "password"); delete(c, "users"); delete(c, "peers") }},
		{"duplicate password", func(c map[string]interface{}) { c["users"] = map[string]interface{}{"alice": "shared-secret"} }},
		{"mtu too small", func(c map[string]interface{}) { c["mtu"] = 200 }},
		{"mtu too large", func(c map[string]interface{}) { c["mtu"] = 70000 }},
		{"bad policy", func(c map[string]interface{}) { c["policy"] = "invalid" }},
		{"bad window", func(c map[string]interface{}) { c["window"] = "560-340" }},
		{"conn-window too small", func(c map[string]interface{}) { c["conn-window"] = "128K" }},
		{"bad max-rate", func(c map[string]interface{}) { c["max-rate"] = "fast" }},
		{"fec-min above fec-gen", func(c map[string]interface{}) { c["fec-min"] = 32 }},
		{"bad fec-target", func(c map[string]interface{}) { c["fec-target"] = 1.5 }},
		{"bad obfs-prefix", func(c map[string]interface{}) { c["obfs-prefix"] = "http" }},
		{"bad look-site", func(c map[string]interface{}) { c["look-site"] = "no-port" }},
		{"bad idle", func(c map[string]interface{}) { c["idle"] = "2days" }},
		{"empty refuse reason", func(c map[string]interface{}) { c["refuse"] = map[string]interface{}{"bob": " "} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := map[string]interface{}{}
			for k, v := range valid {
				cfg[k] = v
			}
			tc.mutate(cfg)
			if err := ValidateTsubasaListenerConfig(cfg); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestGenerateListenersForExportTsubasa(t *testing.T) {
	l := models.Listener{
		Name:     "tsubasa-in",
		Protocol: "tsubasa",
		Listen:   "0.0.0.0",
		Port:     "15300",
		Enabled:  true,
		Config:   `{"password":"shared-secret","mtu":1452,"fec":false,"obfs-prefix":"tls"}`,
	}
	out, err := GenerateListenersForExport([]models.Listener{l})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 listener, got %d", len(out))
	}
	m := out[0]
	if m["type"] != "tsubasa" || m["password"] != "shared-secret" || m["mtu"] != float64(1452) {
		t.Fatalf("unexpected exported listener: %#v", m)
	}
	for _, forbidden := range []string{"udp", "tls", "certificate", "private-key"} {
		if _, exists := m[forbidden]; exists {
			t.Errorf("tsubasa listener YAML must not carry %q: %#v", forbidden, m)
		}
	}
}
