package mui

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gopkg.in/yaml.v3"
)

const shadowTLSTestUUID = "11111111-1111-1111-1111-111111111111"

// The panel's single-node share page is served by this bridge, not by the
// subscription converter. It used to decode ShadowTLS as plain TLS: the link
// carried no shadow-tls-* fields and the client YAML pointed servername at the
// panel certificate instead of the masquerade host, so every copied node
// failed its handshake while the same listener worked through a subscription.
func TestBuildSharesCarryShadowTLSForVLESSAndVMess(t *testing.T) {
	cases := []struct {
		name        string
		protocol    string
		config      string
		wantPass    string
		wantVersion string
	}{
		{
			name:     "vless v3 per-user password",
			protocol: "vless",
			config: `{"shadow-tls":{"enable":true,"version":3,` +
				`"users":[{"name":"alice","password":"st-alice"}],` +
				`"handshake":{"dest":"www.apple.com:443"}}}`,
			wantPass:    "st-alice",
			wantVersion: "3",
		},
		{
			name:     "vmess v2 listener password",
			protocol: "vmess",
			config: `{"shadow-tls":{"enable":true,"version":2,"password":"st-v2",` +
				`"handshake":{"dest":"www.apple.com:443"}}}`,
			wantPass:    "st-v2",
			wantVersion: "2",
		},
		{
			name:     "vmess missing version defaults to 3",
			protocol: "vmess",
			config: `{"shadow-tls":{"enable":true,"password":"st-default",` +
				`"handshake":{"dest":"www.apple.com:443"}}}`,
			wantPass:    "st-default",
			wantVersion: "3",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			listener := shadowTLSListener(c.protocol, c.config)
			shares, err := BuildShares(listener, "edge.example.com", []Cred{{Username: "alice", UUID: shadowTLSTestUUID}})
			if err != nil {
				t.Fatalf("BuildShares: %v", err)
			}
			if len(shares) != 1 {
				t.Fatalf("shares = %d, want 1", len(shares))
			}
			fields := shadowTLSShareFields(t, c.protocol, shares[0].URI)
			if got := fields["shadow-tls-password"]; got != c.wantPass {
				t.Fatalf("shadow-tls-password = %q, want %q (%s)", got, c.wantPass, shares[0].URI)
			}
			if got := fields["shadow-tls-version"]; got != c.wantVersion {
				t.Fatalf("shadow-tls-version = %q, want %q", got, c.wantVersion)
			}
			if got := fields["shadow-tls-sni"]; got != "www.apple.com" {
				t.Fatalf("shadow-tls-sni = %q, want www.apple.com", got)
			}
			if c.protocol == "vmess" {
				if got := fields["tls"]; got != "tls" {
					t.Fatalf("tls = %q, want tls (a wrapper node must not look plaintext)", got)
				}
			} else if got := fields["security"]; got != "tls" {
				t.Fatalf("security = %q, want tls (a wrapper node must not look plaintext)", got)
			}
			if got := fields["sni"]; got != "www.apple.com" {
				t.Fatalf("sni = %q, want the masquerade host www.apple.com", got)
			}
			assertShadowTLSClientYAML(t, shares[0].ClientYAML, c.wantPass, c.wantVersion)
		})
	}
}

func TestBuildShareCarriesShadowTLSForTrojan(t *testing.T) {
	listener := shadowTLSListener("trojan", `{"shadow-tls":{"enable":true,"version":3,`+
		`"users":[{"name":"alice","password":"st-alice"}],`+
		`"handshake":{"dest":"www.apple.com:443"}}}`)
	shares, err := BuildShares(listener, "edge.example.com", []Cred{{Username: "alice", Password: "panel-password"}})
	if err != nil {
		t.Fatalf("BuildShares: %v", err)
	}
	parsed, err := url.Parse(shares[0].URI)
	if err != nil {
		t.Fatalf("parse trojan URI: %v", err)
	}
	query := parsed.Query()
	if got := query.Get("security"); got != "tls" {
		t.Fatalf("security = %q, want tls (not the wrapper name)", got)
	}
	if got := query.Get("shadow-tls-password"); got != "st-alice" {
		t.Fatalf("shadow-tls-password = %q", got)
	}
	if got := query.Get("sni"); got != "www.apple.com" {
		t.Fatalf("sni = %q, want www.apple.com", got)
	}
	assertShadowTLSClientYAML(t, shares[0].ClientYAML, "st-alice", "3")
}

// A listener without ShadowTLS must keep emitting an ordinary TLS node and the
// access SNI; the wrapper branch must not leak into the common path.
func TestBuildSharesPlainTLSUnchanged(t *testing.T) {
	listener := shadowTLSListener("vless", `{}`)
	shares, err := BuildShares(listener, "edge.example.com", []Cred{{Username: "alice", UUID: shadowTLSTestUUID}})
	if err != nil {
		t.Fatalf("BuildShares: %v", err)
	}
	if strings.Contains(shares[0].URI, "shadow-tls") {
		t.Fatalf("plain TLS link must not carry wrapper fields: %s", shares[0].URI)
	}
	parsed, err := url.Parse(shares[0].URI)
	if err != nil {
		t.Fatalf("parse URI: %v", err)
	}
	if got := parsed.Query().Get("sni"); got != "panel.example" {
		t.Fatalf("sni = %q, want the access SNI", got)
	}
}

func shadowTLSListener(protocol, config string) models.Listener {
	return models.Listener{
		Name: "st-node", Protocol: protocol, Type: protocol, Port: "443",
		BindAddress: "0.0.0.0", Enabled: true, TLS: true,
		AccessSNI: "panel.example", Config: config,
	}
}

// shadowTLSShareFields normalizes the two share grammars into one map: VMess
// hides its fields in base64 JSON, VLESS/Trojan use the query string.
func shadowTLSShareFields(t *testing.T, protocol, uri string) map[string]string {
	t.Helper()
	if protocol != "vmess" {
		parsed, err := url.Parse(uri)
		if err != nil {
			t.Fatalf("parse URI: %v", err)
		}
		out := map[string]string{}
		for key, value := range parsed.Query() {
			if len(value) > 0 {
				out[key] = value[0]
			}
		}
		return out
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "vmess://"))
	if err != nil {
		t.Fatalf("decode vmess payload: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse vmess payload: %v", err)
	}
	out := map[string]string{}
	for key, value := range payload {
		if s, ok := value.(string); ok {
			out[key] = s
		}
	}
	return out
}

func assertShadowTLSClientYAML(t *testing.T, raw []byte, wantPass, wantVersion string) {
	t.Helper()
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse client YAML: %v\n%s", err, raw)
	}
	if len(doc.Proxies) != 1 {
		t.Fatalf("proxies = %d, want 1\n%s", len(doc.Proxies), raw)
	}
	proxy := doc.Proxies[0]
	opts, ok := proxy["shadow-tls-opts"].(map[string]any)
	if !ok {
		t.Fatalf("client YAML missing shadow-tls-opts:\n%s", raw)
	}
	if got, _ := opts["password"].(string); got != wantPass {
		t.Fatalf("shadow-tls-opts.password = %v, want %s", opts["password"], wantPass)
	}
	if got := stringify(opts["version"]); got != wantVersion {
		t.Fatalf("shadow-tls-opts.version = %v, want %s", opts["version"], wantVersion)
	}
	// VLESS/VMess use servername, Trojan uses sni. Either way the wrapper host
	// must win over the listener's access SNI.
	host := stringify(proxy["servername"])
	if host == "" {
		host = stringify(proxy["sni"])
	}
	if host != "www.apple.com" {
		t.Fatalf("client TLS host = %q, want www.apple.com\n%s", host, raw)
	}
}

func stringify(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.Itoa(int(v))
	}
	return ""
}
