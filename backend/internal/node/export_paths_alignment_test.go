package node_test

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mui"
	"github.com/kazeyukiro/3m-ui/backend/internal/node"
	"github.com/kazeyukiro/3m-ui/backend/internal/protocol"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gopkg.in/yaml.v3"
)

// The panel exposes one listener through several builders: the panel port
// (internal/mui), the 3m-ui registry (internal/protocol), the legacy URI
// builders (internal/node) and the subscription converter. They used to agree
// only by accident, so a merge in one path silently regressed another. These
// tests pin the user-visible fields that must be identical.

const (
	aliceUUID = "11111111-1111-1111-1111-111111111111"
	bobUUID   = "22222222-2222-2222-2222-222222222222"
	// X25519 private key in the raw base64url form mihomo stores.
	realityPrivateKey = "EOdS0Bg5RXxFC1o-gf1FdrZ2xqi1ziPX71M2V6aCRkU"
)

type exportFixture struct {
	name     string
	listener models.Listener
	creds    []user.Credential
}

func fixture(id uint, proto, cfg string, creds ...user.Credential) exportFixture {
	return exportFixture{
		name: "node-" + proto,
		listener: models.Listener{
			BaseModel: models.BaseModel{ID: id},
			Name:      "node-" + proto, Protocol: proto, Type: proto,
			Port: "443", BindAddress: "0.0.0.0", Enabled: true, TLS: true,
			AccessSNI: "panel.example.com", Config: cfg,
		},
		creds: creds,
	}
}

func (f exportFixture) muiShares(t *testing.T) []muiShare {
	t.Helper()
	creds := make([]mui.Cred, 0, len(f.creds))
	for _, c := range f.creds {
		creds = append(creds, mui.Cred{Username: c.Username, Password: c.Password, UUID: c.UUID})
	}
	shares, err := mui.BuildShares(f.listener, "edge.example.com", creds)
	if err != nil {
		t.Fatalf("mui: %v", err)
	}
	out := make([]muiShare, 0, len(shares))
	for _, share := range shares {
		out = append(out, muiShare{URI: share.URI, YAML: string(share.ClientYAML)})
	}
	return out
}

func (f exportFixture) protocolShares(t *testing.T) []muiShare {
	t.Helper()
	creds := make([]protocol.UserCred, 0, len(f.creds))
	for _, c := range f.creds {
		creds = append(creds, protocol.UserCred{Username: c.Username, Password: c.Password, UUID: c.UUID})
	}
	shares, err := protocol.ExportShares(f.listener, "edge.example.com", creds)
	if err != nil {
		t.Fatalf("protocol: %v", err)
	}
	out := make([]muiShare, 0, len(shares))
	for _, share := range shares {
		out = append(out, muiShare{URI: share.URI, YAML: share.ClientYAML})
	}
	return out
}

func (f exportFixture) nodeURIs(t *testing.T) []string {
	t.Helper()
	uris, err := node.ClientURIsWithCredentials(f.listener, "edge.example.com", f.creds)
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	return uris
}

func (f exportFixture) converterYAML(t *testing.T) string {
	t.Helper()
	out, err := converter.ExportClientYAML(f.listener, "edge.example.com", f.creds)
	if err != nil {
		t.Fatalf("converter: %v", err)
	}
	return out
}

type muiShare struct {
	URI  string
	YAML string
}

func TestExportPathsAgreeOnShadowTLS(t *testing.T) {
	cases := []struct {
		name     string
		fixture  exportFixture
		perUser  map[string]string // username -> expected shadow-tls-password
		wantSNI  string
		wantVer  string
		uriCount int
	}{
		{
			name: "vless-v3-two-users",
			fixture: fixture(101, "vless", `{
				"users":[{"username":"alice","uuid":"`+aliceUUID+`"},{"username":"bob","uuid":"`+bobUUID+`"}],
				"shadow-tls":{"enable":true,"version":3,
					"users":[{"name":"alice","password":"st-alice"},{"name":"bob","password":"st-bob"}],
					"handshake":{"dest":"www.apple.com:443"}}}`,
				user.Credential{Username: "alice", UUID: aliceUUID},
				user.Credential{Username: "bob", UUID: bobUUID},
			),
			perUser:  map[string]string{"alice": "st-alice", "bob": "st-bob"},
			wantSNI:  "www.apple.com",
			wantVer:  "3",
			uriCount: 2,
		},
		{
			name: "vmess-v2-shared-password",
			fixture: fixture(102, "vmess", `{
				"users":[{"username":"alice","uuid":"`+aliceUUID+`"}],
				"shadow-tls":{"enable":true,"version":2,"password":"st-shared",
					"handshake":{"dest":"www.apple.com:443"}}}`,
				user.Credential{Username: "alice", UUID: aliceUUID},
			),
			perUser:  map[string]string{"alice": "st-shared"},
			wantSNI:  "www.apple.com",
			wantVer:  "2",
			uriCount: 1,
		},
		{
			name: "trojan-v3",
			fixture: fixture(103, "trojan", `{
				"users":[{"username":"alice","password":"tpw"}],
				"shadow-tls":{"enable":true,"version":3,
					"users":[{"name":"alice","password":"st-alice"}],
					"handshake":{"dest":"www.apple.com:443"}}}`,
				user.Credential{Username: "alice", Password: "tpw"},
			),
			perUser:  map[string]string{"alice": "st-alice"},
			wantSNI:  "www.apple.com",
			wantVer:  "3",
			uriCount: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			muiShares := tc.fixture.muiShares(t)
			protocolShares := tc.fixture.protocolShares(t)
			nodeURIs := tc.fixture.nodeURIs(t)

			if len(muiShares) != tc.uriCount || len(protocolShares) != tc.uriCount || len(nodeURIs) != tc.uriCount {
				t.Fatalf("share counts differ: mui=%d protocol=%d node=%d", len(muiShares), len(protocolShares), len(nodeURIs))
			}
			for index, username := range []string{"alice", "bob"}[:tc.uriCount] {
				wantPassword := tc.perUser[username]
				for label, uri := range map[string]string{
					"mui":      muiShares[index].URI,
					"protocol": protocolShares[index].URI,
					"node":     nodeURIs[index],
				} {
					params := uriParams(t, uri)
					if got := params["shadow-tls-password"]; got != wantPassword {
						t.Fatalf("%s %s: shadow-tls-password = %q, want %q", username, label, got, wantPassword)
					}
					if got := params["shadow-tls-version"]; got != tc.wantVer {
						t.Fatalf("%s %s: shadow-tls-version = %q, want %q", username, label, got, tc.wantVer)
					}
					if got := params["shadow-tls-sni"]; got != tc.wantSNI {
						t.Fatalf("%s %s: shadow-tls-sni = %q, want %q", username, label, got, tc.wantSNI)
					}
					if got := params["sni"]; got != tc.wantSNI {
						t.Fatalf("%s %s: sni = %q, want the wrapper host %q", username, label, got, tc.wantSNI)
					}
					// VMess encodes the security mode in `tls`; VLESS/Trojan use
					// the `security` query field.
					security := params["security"]
					if security == "" {
						security = params["tls"]
					}
					if security != "tls" {
						t.Fatalf("%s %s: security = %q, want tls", username, label, security)
					}
				}
			}

			// Client YAML: every path must carry the same wrapper block and SNI.
			for index := range muiShares {
				wantPassword := tc.perUser[[]string{"alice", "bob"}[index]]
				for label, raw := range map[string]string{
					"mui":      muiShares[index].YAML,
					"protocol": protocolShares[index].YAML,
				} {
					proxy := firstProxy(t, raw)
					opts, _ := proxy["shadow-tls-opts"].(map[string]interface{})
					if got, _ := opts["password"].(string); got != wantPassword {
						t.Fatalf("%s %s YAML: shadow-tls-opts.password = %q, want %q", label, []string{"alice", "bob"}[index], got, wantPassword)
					}
					if host := tlsHost(proxy); host != tc.wantSNI {
						t.Fatalf("%s YAML: TLS host = %q, want %q", label, host, tc.wantSNI)
					}
				}
			}
			for _, proxy := range proxiesOf(t, tc.fixture.converterYAML(t)) {
				opts, _ := proxy["shadow-tls-opts"].(map[string]interface{})
				password, _ := opts["password"].(string)
				if !containsValue(tc.perUser, password) {
					t.Fatalf("converter YAML: shadow-tls-opts.password = %q, want one of the per-user secrets", password)
				}
				if host := tlsHost(proxy); host != tc.wantSNI {
					t.Fatalf("converter YAML: TLS host = %q, want %q", host, tc.wantSNI)
				}
			}
		})
	}
}

func TestExportPathsAgreeOnSS2022(t *testing.T) {
	fx := fixture(201, "shadowsocks", `{
		"cipher":"2022-blake3-aes-128-gcm","password":"srv-psk",
		"users":{"alice":"u-alice","bob":"u-bob"}}`,
		user.Credential{Username: "alice", Password: "panel-pw"},
		user.Credential{Username: "bob", Password: "panel-pw2"},
	)
	want := map[string]string{
		"alice": "srv-psk:u-alice",
		"bob":   "srv-psk:u-bob",
	}

	muiShares := fx.muiShares(t)
	protocolShares := fx.protocolShares(t)
	if len(muiShares) != 2 || len(protocolShares) != 2 {
		t.Fatalf("share counts: mui=%d protocol=%d", len(muiShares), len(protocolShares))
	}
	for index, username := range []string{"alice", "bob"} {
		// Shadowsocks issues one secret per subscription request; the node
		// builder therefore takes a single credential at a time.
		nodeURIs := fixture(201, "shadowsocks", fx.listener.Config, fx.creds[index]).nodeURIs(t)
		if len(nodeURIs) != 1 {
			t.Fatalf("%s: node produced %d URIs, want 1", username, len(nodeURIs))
		}
		for label, uri := range map[string]string{
			"mui": muiShares[index].URI, "protocol": protocolShares[index].URI, "node": nodeURIs[0],
		} {
			if got := ssPassword(t, uri); got != want[username] {
				t.Fatalf("%s %s: ss password = %q, want %q", username, label, got, want[username])
			}
		}
	}

	// The Clash-style export must not fall back to the panel account password.
	proxies := proxiesOf(t, fx.converterYAML(t))
	if len(proxies) != 1 {
		t.Fatalf("converter produced %d proxies, want 1", len(proxies))
	}
	if got, _ := proxies[0]["password"].(string); got != want["alice"] {
		t.Fatalf("converter password = %q, want %q", got, want["alice"])
	}
}

func TestExportPathsAgreeOnRealityIdentity(t *testing.T) {
	fx := fixture(301, "vless", `{
		"users":[{"username":"alice","uuid":"`+aliceUUID+`"}],
		"reality-config":{"dest":"www.microsoft.com:443","private-key":"`+realityPrivateKey+`",
			"short-id":["abcd1234"],"server-names":["www.microsoft.com"]}}`,
		user.Credential{Username: "alice", UUID: aliceUUID},
	)

	var publicKey string
	for label, uri := range map[string]string{
		"mui":      fx.muiShares(t)[0].URI,
		"protocol": fx.protocolShares(t)[0].URI,
		"node":     fx.nodeURIs(t)[0],
	} {
		params := uriParams(t, uri)
		if params["security"] != "reality" {
			t.Fatalf("%s: security = %q, want reality", label, params["security"])
		}
		if params["sni"] != "www.microsoft.com" {
			t.Fatalf("%s: sni = %q, want the camouflage server name", label, params["sni"])
		}
		if params["pbk"] == "" {
			t.Fatalf("%s: pbk is empty", label)
		}
		if publicKey == "" {
			publicKey = params["pbk"]
		} else if params["pbk"] != publicKey {
			t.Fatalf("%s: pbk = %q, other paths use %q", label, params["pbk"], publicKey)
		}
	}

	for label, raw := range map[string]string{
		"mui":       fx.muiShares(t)[0].YAML,
		"converter": fx.converterYAML(t),
	} {
		proxy := firstProxy(t, raw)
		opts, _ := proxy["reality-opts"].(map[string]interface{})
		if got, _ := opts["public-key"].(string); got != publicKey {
			t.Fatalf("%s YAML: reality-opts.public-key = %q, want %q", label, got, publicKey)
		}
		if host, _ := proxy["servername"].(string); host != "www.microsoft.com" {
			t.Fatalf("%s YAML: servername = %q, want the camouflage server name", label, host)
		}
	}
}

func TestExportPathsRejectRealityWithoutKey(t *testing.T) {
	fx := fixture(302, "vless", `{
		"users":[{"username":"alice","uuid":"`+aliceUUID+`"}],
		"reality-config":{"dest":"www.microsoft.com:443","short-id":["abcd1234"],"server-names":["www.microsoft.com"]}}`,
		user.Credential{Username: "alice", UUID: aliceUUID},
	)
	muiCreds := []mui.Cred{{Username: "alice", UUID: aliceUUID}}
	if _, err := mui.BuildShares(fx.listener, "edge.example.com", muiCreds); err == nil {
		t.Fatal("mui accepted a REALITY listener without a key")
	}
	protoCreds := []protocol.UserCred{{Username: "alice", UUID: aliceUUID}}
	if _, err := protocol.ExportShares(fx.listener, "edge.example.com", protoCreds); err == nil {
		t.Fatal("protocol registry accepted a REALITY listener without a key")
	}
	if _, err := node.ClientURIsWithCredentials(fx.listener, "edge.example.com", fx.creds); err == nil {
		t.Fatal("URI builder accepted a REALITY listener without a key")
	}
	if _, err := converter.ExportClientYAML(fx.listener, "edge.example.com", fx.creds); err == nil {
		t.Fatal("converter accepted a REALITY listener without a key")
	}
}

func TestExportPathsAgreeOnSnellVersion(t *testing.T) {
	fx := fixture(401, "snell", `{"psk":"snell-psk","version":5,"obfs-opts":{"mode":"http","host":"bing.com"}}`,
		user.Credential{Username: "alice", Password: "snell-psk"},
	)
	if got := uriParams(t, fx.nodeURIs(t)[0])["version"]; got != "5" {
		t.Fatalf("URI version = %q, want 5", got)
	}
	for label, raw := range map[string]string{
		"protocol":  fx.protocolShares(t)[0].YAML,
		"converter": fx.converterYAML(t),
	} {
		proxy := firstProxy(t, raw)
		if got := numberString(proxy["version"]); got != "5" {
			t.Fatalf("%s YAML: version = %v, want 5", label, proxy["version"])
		}
		opts, _ := proxy["obfs-opts"].(map[string]interface{})
		if opts == nil || opts["mode"] != "http" || opts["host"] != "bing.com" {
			t.Fatalf("%s YAML: obfs-opts = %v, want mode=http host=bing.com", label, opts)
		}
	}
}

func uriParams(t *testing.T, uri string) map[string]string {
	t.Helper()
	uri = strings.TrimSpace(uri)
	if uri == "" {
		t.Fatal("empty share URI")
	}
	if strings.HasPrefix(uri, "vmess://") {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "vmess://"))
		if err != nil {
			t.Fatalf("decode vmess URI: %v", err)
		}
		var obj map[string]string
		tryJSON(raw, &obj)
		if obj == nil {
			var generic map[string]interface{}
			tryJSON(raw, &generic)
			obj = map[string]string{}
			for key, value := range generic {
				if text, ok := value.(string); ok {
					obj[key] = text
				}
			}
		}
		return obj
	}
	parsed, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse %q: %v", uri, err)
	}
	params := map[string]string{}
	for key, values := range parsed.Query() {
		if len(values) > 0 {
			params[key] = values[0]
		}
	}
	return params
}

func ssPassword(t *testing.T, uri string) string {
	t.Helper()
	body := strings.TrimPrefix(strings.TrimSpace(uri), "ss://")
	if index := strings.Index(body, "#"); index >= 0 {
		body = body[:index]
	}
	if index := strings.Index(body, "?"); index >= 0 {
		body = body[:index]
	}
	at := strings.LastIndex(body, "@")
	if at < 0 {
		t.Fatalf("ss URI has no userinfo: %s", uri)
	}
	userinfo := body[:at]
	for _, decode := range []func(string) ([]byte, error){
		base64.RawURLEncoding.DecodeString, base64.URLEncoding.DecodeString,
		base64.StdEncoding.DecodeString, base64.RawStdEncoding.DecodeString,
	} {
		raw, err := decode(userinfo)
		if err == nil {
			parts := strings.SplitN(string(raw), ":", 2)
			if len(parts) == 2 {
				return parts[1]
			}
		}
	}
	t.Fatalf("cannot decode ss userinfo: %s", userinfo)
	return ""
}

func proxiesOf(t *testing.T, raw string) []map[string]interface{} {
	t.Helper()
	var doc struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("parse client YAML: %v", err)
	}
	return doc.Proxies
}

// tlsHost returns the identity a client verifies: VLESS/VMess use servername,
// Trojan uses sni.
func tlsHost(proxy map[string]interface{}) string {
	if host, _ := proxy["servername"].(string); host != "" {
		return host
	}
	host, _ := proxy["sni"].(string)
	return host
}

func firstProxy(t *testing.T, raw string) map[string]interface{} {
	t.Helper()
	proxies := proxiesOf(t, raw)
	if len(proxies) == 0 {
		t.Fatal("client YAML has no proxies")
	}
	return proxies[0]
}

func tryJSON(raw []byte, target interface{}) {
	_ = json.Unmarshal(raw, target)
}

func containsValue(values map[string]string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

func numberString(value interface{}) string {
	switch typed := value.(type) {
	case int:
		return strings.TrimSpace(jsonNumber(typed))
	case float64:
		return strings.TrimSpace(jsonNumber(int(typed)))
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}

func jsonNumber(value int) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}
