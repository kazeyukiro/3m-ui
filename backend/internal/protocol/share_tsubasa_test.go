package protocol

import (
	"strings"
	"testing"
)

func TestTsubasaShareBuildsDocumentedClientYAMLOnly(t *testing.T) {
	node := NodeModel{
		Name:       "tsubasa-in",
		Protocol:   "tsubasa",
		PublicHost: "proxy.example.com",
		Port:       "15300",
		Enabled:    true,
		Generic: map[string]interface{}{
			"password":    "shared-secret",
			"mtu":         1452,
			"policy":      "auto",
			"max-rate":    "100M",
			"obfs-prefix": "tls",
			"look-site":   "auto",
		},
	}
	share, err := (TsubasaCompiler{}).BuildShare(ShareInput{
		Node: node,
		User: UserCred{Username: "alice", Password: "bound-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if share.URI != "" || share.QRContent != "" {
		t.Fatalf("tsubasa has no standard share URI; must not fabricate one: %#v", share)
	}
	y := share.ClientYAML
	for _, want := range []string{
		"type: tsubasa",
		"server: proxy.example.com",
		"port: 15300",
		"password: bound-secret",
		"udp: true",
		"mtu: 1452",
		"max-rate: 100M",
		"obfs: true",
		"obfs-prefix: tls",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("client YAML missing %q:\n%s", want, y)
		}
	}
	for _, unwanted := range []string{"look-site", "certificate", "tls: true", "servername"} {
		if strings.Contains(y, unwanted) {
			t.Errorf("client YAML must not contain %q:\n%s", unwanted, y)
		}
	}
}

func TestTsubasaCompileUsesUsersMapAndDropsUDPFlag(t *testing.T) {
	out, err := (TsubasaCompiler{}).Compile(CompileInput{
		Name:     "tsubasa-in",
		Protocol: "tsubasa",
		Listen:   "0.0.0.0",
		Port:     "15300",
		UDP:      true,
		TLS:      true,
		Config: map[string]interface{}{
			"password": "shared-secret",
			"mtu":      1452,
			"fec":      false,
		},
		Users: []UserCred{{Username: "alice", Password: "bound-secret"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["type"] != "tsubasa" || out["password"] != nil {
		t.Fatalf("bound users must replace the shared password: %#v", out)
	}
	users, ok := out["users"].(map[string]interface{})
	if !ok || users["alice"] != "bound-secret" {
		t.Fatalf("expected users map with alice: %#v", out["users"])
	}
	if _, exists := out["udp"]; exists {
		t.Errorf("tsubasa listener has no udp field: %#v", out)
	}
	if _, exists := out["tls"]; exists {
		t.Errorf("tsubasa listener has no tls field: %#v", out)
	}
}
