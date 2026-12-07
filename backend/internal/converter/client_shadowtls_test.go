package converter_test

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/node"
	"gopkg.in/yaml.v3"
)

const shadowTLSBlock = `"shadow-tls":{"enable":true,"version":3,"password":"stpw","handshake":{"dest":"www.apple.com:443"}}`

// Loon implements ShadowTLS for Shadowsocks only. Its node manual also prints
// VMess/VLESS examples with over-tls=false and shadow-tls-*, but the client
// does not implement those parameters: the line imports as a plain TCP node
// that can never authenticate. The SS wrapper travels inside the SIP003 plugin
// string, and loonSSPlugin used to ignore it, emitting a bare SS node that the
// server's wrapper rejects.
func TestLoonSSShadowTLSReadsPlugin(t *testing.T) {
	l := models.Listener{
		Name: "ss-st", Protocol: "shadowsocks", Port: "443", Enabled: true,
		Config: `{"cipher":"aes-128-gcm","password":"pw",` + shadowTLSBlock + `}`,
	}
	db, pu := seedUserListener(t, l, "alice")
	raw, err := converter.GenerateUserLoonSubscription(db, *pu, nil, node.ClientURIsWithCredentials)
	if err != nil {
		t.Fatalf("loon subscription: %v", err)
	}
	line := string(raw)
	for _, want := range []string{
		`shadow-tls-password="stpw"`,
		"shadow-tls-sni=www.apple.com",
		"shadow-tls-version=3",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("loon SS line missing %q:\n%s", want, line)
		}
	}
	if strings.Contains(line, "obfs-name=") {
		t.Fatalf("ShadowTLS must not be rendered as simple-obfs:\n%s", line)
	}
}

// Regression: VMess/VLESS ShadowTLS must degrade to a comment. Rendering the
// node with shadow-tls-* produced a policy line that Loon imports as plain
// TCP and then fails to authenticate against the server's wrapper.
func TestLoonVMessVLESSShadowTLSAreSkipped(t *testing.T) {
	cases := []struct {
		proto, cfg string
	}{
		{"vmess", `{"users":[{"username":"alice","uuid":"11111111-1111-1111-1111-111111111111"}],` + shadowTLSBlock + `}`},
		{"vless", `{"users":[{"username":"alice","uuid":"11111111-1111-1111-1111-111111111111"}],` + shadowTLSBlock + `}`},
	}
	for _, c := range cases {
		l := models.Listener{Name: c.proto + "-st", Protocol: c.proto, Port: "443", Enabled: true, Config: c.cfg}
		db, pu := seedUserListener(t, l, "alice")
		raw, err := converter.GenerateUserLoonSubscription(db, *pu, nil, node.ClientURIsWithCredentials)
		if err != nil {
			t.Fatalf("%s loon subscription: %v", c.proto, err)
		}
		out := string(raw)
		if !strings.Contains(out, "# "+c.proto+"-st:") || !strings.Contains(out, "ShadowTLS") {
			t.Fatalf("%s must degrade to a comment naming ShadowTLS:\n%s", c.proto, out)
		}
		if strings.Contains(out, "VMess,") || strings.Contains(out, "VLESS,") {
			t.Fatalf("%s must not render a policy line:\n%s", c.proto, out)
		}
		for _, forbidden := range []string{"shadow-tls-password=", "shadow-tls-sni=", "shadow-tls-version=", "over-tls=false"} {
			if strings.Contains(out, forbidden) {
				t.Fatalf("%s must not emit %q:\n%s", c.proto, forbidden, out)
			}
		}
	}
}

// Mihomo terminates ShadowTLS at the masquerade host. The client SNI must be
// that host; the listener certificate/access_sni used to leak into the YAML,
// so the handshake went to the wrong identity.
func TestMihomoShadowTLSClientUsesHandshakeSNI(t *testing.T) {
	l := models.Listener{
		Name: "vmess-st", Protocol: "vmess", Port: "443", Enabled: true,
		Config: `{"users":[{"username":"alice","uuid":"11111111-1111-1111-1111-111111111111"}],` + shadowTLSBlock + `}`,
	}
	db, pu := seedUserListener(t, l, "alice")
	raw, err := converter.GenerateUserRawConfig(db, *pu, nil)
	if err != nil {
		t.Fatalf("mihomo subscription: %v", err)
	}
	var doc struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Proxies) != 1 {
		t.Fatalf("expected 1 proxy, got %d:\n%s", len(doc.Proxies), raw)
	}
	p := doc.Proxies[0]
	if got := p["servername"]; got != "www.apple.com" {
		t.Fatalf("servername = %v, want www.apple.com\n%s", got, raw)
	}
	if got := p["sni"]; got != "www.apple.com" {
		t.Fatalf("sni = %v, want www.apple.com\n%s", got, raw)
	}
	if _, ok := p["shadow-tls-opts"]; !ok {
		t.Fatalf("shadow-tls-opts missing:\n%s", raw)
	}
}
