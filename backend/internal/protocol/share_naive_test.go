package protocol

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
)

func TestNaiveShareBuildsDocumentedClientYAMLOnly(t *testing.T) {
	certPEM, keyPEM, err := certutil.GenerateSelfSigned("proxy.example.com")
	if err != nil {
		t.Fatal(err)
	}
	_ = keyPEM
	node := NodeModel{
		Name:        "naive-in-1",
		Protocol:    "naive",
		PublicHost:  "proxy.example.com",
		Port:        "10823",
		Enabled:     true,
		Certificate: certPEM,
		Generic: map[string]interface{}{
			"network": []interface{}{"tcp", "udp"},
			"sni":     "proxy.example.com",
		},
	}
	share, err := (NaiveCompiler{}).BuildShare(ShareInput{
		Node: node,
		User: UserCred{Username: "alice", Password: "secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if share.URI != "" {
		t.Fatalf("naive has no documented URI scheme; must not fabricate one: %q", share.URI)
	}
	y := share.ClientYAML
	for _, want := range []string{
		"type: naive",
		"server: proxy.example.com",
		"port: 10823",
		"username: alice",
		"password: secret",
		"sni: proxy.example.com",
		"ca: |",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("client YAML missing %q:\n%s", want, y)
		}
	}
	for _, unwanted := range []string{"skip-cert-verify", "servername", "protocol: quic", "protocol: http", "udp: true"} {
		if strings.Contains(y, unwanted) {
			t.Errorf("client YAML must not contain %q:\n%s", unwanted, y)
		}
	}
}

func TestNaiveShareProtocolSelection(t *testing.T) {
	tcpPlain := NodeModel{
		Name:       "plain",
		Protocol:   "naive",
		PublicHost: "proxy.example.com",
		Port:       "10823",
		Enabled:    true,
		Generic:    map[string]interface{}{"network": []interface{}{"tcp"}},
	}
	share, err := (NaiveCompiler{}).BuildShare(ShareInput{Node: tcpPlain, User: UserCred{Username: "a", Password: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(share.ClientYAML, "protocol: http") {
		t.Fatalf("tcp-only plaintext should set protocol: http:\n%s", share.ClientYAML)
	}

	certPEM, _, err := certutil.GenerateSelfSigned("proxy.example.com")
	if err != nil {
		t.Fatal(err)
	}
	quicOnly := NodeModel{
		Name:        "quic",
		Protocol:    "naive",
		PublicHost:  "proxy.example.com",
		Port:        "10823",
		Enabled:     true,
		Certificate: certPEM,
		Generic:     map[string]interface{}{"network": []interface{}{"udp"}},
	}
	share, err = (NaiveCompiler{}).BuildShare(ShareInput{Node: quicOnly, User: UserCred{Username: "a", Password: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(share.ClientYAML, "protocol: quic") {
		t.Fatalf("udp-only should set protocol: quic:\n%s", share.ClientYAML)
	}
}
