package config

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Generated rather than pasted: pem.Decode (which the core uses) requires a
// real base64 body, and a hand-written placeholder is easy to get wrong.
var (
	testCACert     = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("test-ca-certificate")}))
	testClientCert = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("test-client-certificate")}))
	testClientKey  = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("test-client-private-key")}))
	// OpenVPN static keys are 2048-bit: 512 hex characters.
	testStaticKey = "-----BEGIN OpenVPN Static key V1-----\n" + strings.Repeat("0123456789abcdef", 32) +
		"\n-----END OpenVPN Static key V1-----"
)

func openVPNProxy(options map[string]interface{}) ProxyEntry {
	opts := map[string]interface{}{"ca": testCACert}
	for key, value := range options {
		opts[key] = value
	}
	return ProxyEntry{Name: "ovpn", Type: "openvpn", Server: "vpn.example.com", Port: 1194, Options: opts}
}

func TestValidateOpenVPNAuthModes(t *testing.T) {
	cases := []struct {
		name    string
		options map[string]interface{}
		wantErr string
	}{
		{
			name:    "auth-user-pass",
			options: map[string]interface{}{"username": "user", "password": "pass"},
		},
		{
			name:    "certificate pair",
			options: map[string]interface{}{"cert": testClientCert, "key": testClientKey},
		},
		{
			name:    "certificate pair with username",
			options: map[string]interface{}{"cert": testClientCert, "key": testClientKey, "username": "user"},
		},
		{
			name:    "neither certificate nor username",
			options: map[string]interface{}{},
			wantErr: "requires either cert+key or username",
		},
		{
			name:    "cert without key",
			options: map[string]interface{}{"cert": testClientCert},
			wantErr: "cert and key must both be set",
		},
		{
			name:    "key without cert",
			options: map[string]interface{}{"key": testClientKey},
			wantErr: "cert and key must both be set",
		},
		{
			name:    "cert is not PEM",
			options: map[string]interface{}{"cert": "not a certificate", "key": testClientKey},
			wantErr: "cert is not a PEM block",
		},
		{
			name:    "key is not PEM",
			options: map[string]interface{}{"cert": testClientCert, "key": "plaintext"},
			wantErr: "key is not a PEM block",
		},
		{
			name:    "ca is not PEM",
			options: map[string]interface{}{"username": "user", "ca": "-----BEGIN CERTIFICATE-----\nnot base64!!\n-----END CERTIFICATE-----"},
			wantErr: "ca must be an inline PEM certificate block",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOpenVPNOptions(openVPNProxy(tc.options))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateOpenVPNTLSOptionsAreMutuallyExclusive(t *testing.T) {
	auth := map[string]interface{}{"username": "user"}
	with := func(extra map[string]interface{}) map[string]interface{} {
		out := map[string]interface{}{}
		for k, v := range auth {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	cases := []struct {
		name    string
		options map[string]interface{}
		wantErr string
	}{
		{"tls-auth only", with(map[string]interface{}{"tls-auth": testStaticKey}), ""},
		{"tls-crypt only", with(map[string]interface{}{"tls-crypt": testStaticKey}), ""},
		{"tls-crypt-v2 only", with(map[string]interface{}{"tls-crypt-v2": "client-key"}), ""},
		{"tls-auth with tls-crypt", with(map[string]interface{}{"tls-auth": testStaticKey, "tls-crypt": testStaticKey}), "cannot be combined"},
		{"tls-auth with tls-crypt-v2", with(map[string]interface{}{"tls-auth": testStaticKey, "tls-crypt-v2": "client-key"}), "cannot be combined"},
		{"tls-crypt with tls-crypt-v2", with(map[string]interface{}{"tls-crypt": testStaticKey, "tls-crypt-v2": "client-key"}), "cannot be combined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOpenVPNOptions(openVPNProxy(tc.options))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateOpenVPNClosedValueSets(t *testing.T) {
	base := map[string]interface{}{"username": "user"}
	with := func(key string, value interface{}) map[string]interface{} {
		out := map[string]interface{}{}
		for k, v := range base {
			out[k] = v
		}
		out[key] = value
		return out
	}
	invalid := []struct {
		key     string
		value   interface{}
		wantErr string
	}{
		{"proto", "icmp", "proto must be udp or tcp"},
		{"dev", "tap", "dev only supports tun"},
		{"cipher", "ROT13", "unsupported openvpn cipher"},
		{"auth", "CRC32", "unsupported openvpn auth"},
		{"comp-lzo", "maybe", "comp-lzo must be"},
		{"key-direction", "2", "key-direction must be 0 or 1"},
		{"data-ciphers-fallback", "ROT13", "unsupported openvpn data-ciphers-fallback"},
		{"ping", -1, "ping must be non-negative"},
		{"ping-restart", -1, "ping-restart must be non-negative"},
		{"tran-window", -1, "tran-window must be non-negative"},
		{"handshake-timeout", -1, "handshake-timeout must be non-negative"},
		{"mtu", -1, "mtu must be non-negative"},
		{"ping", "soon", "ping must be an integer"},
		{"ip-stack", map[string]interface{}{"mode": "netstack"}, "ip-stack mode must be"},
		{"ip-stack", map[string]interface{}{"congestion-controller": "vegas"}, "congestion-controller"},
		// A static key the core would refuse at load time: 128 bytes of zeros.
		{"tls-auth", "-----BEGIN OpenVPN Static key V1-----\n" + strings.Repeat("0", 256) + "\n-----END OpenVPN Static key V1-----", "256-byte static key"},
		{"tls-crypt", "not-hex-at-all", "not valid hexadecimal"},
	}
	for _, tc := range invalid {
		t.Run(tc.key+"="+tc.wantErr, func(t *testing.T) {
			err := validateOpenVPNOptions(openVPNProxy(with(tc.key, tc.value)))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}

	valid := []struct {
		key   string
		value interface{}
	}{
		{"proto", "tcp"},
		{"cipher", "aes-256-gcm"},
		{"cipher", "AES-CBC"},
		{"auth", "sha-1"},
		{"comp-lzo", "adaptive"},
		{"key-direction", "1"},
		{"data-ciphers", []interface{}{"AES-256-GCM", "chacha20-poly1305"}},
		{"data-ciphers-fallback", "AES-128-CBC"},
		{"ping", 10},
		{"tran-window", float64(3600)},
		{"udp", true},
		{"ip-stack", map[string]interface{}{"mode": "gvisor", "congestion-controller": "bbr"}},
		{"peer-info", map[string]interface{}{"IV_HWADDR": "52:54:00:ff:72:87"}},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.key, func(t *testing.T) {
			if err := validateOpenVPNOptions(openVPNProxy(with(tc.key, tc.value))); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// The panel stores options as JSON and re-emits them as YAML, so an inline
// multi-line certificate has to survive that round-trip byte for byte —
// otherwise the core rejects a certificate the user pasted verbatim.
func TestOpenVPNInlineBlocksSurviveYAMLRoundTrip(t *testing.T) {
	proxy := openVPNProxy(map[string]interface{}{
		"username":    "user",
		"password":    "pass",
		"proto":       "udp",
		"udp":         true,
		"peer-info":   map[string]interface{}{"IV_HWADDR": "52:54:00:ff:72:87"},
		"tran-window": 3600,
	})
	emitted := proxyEntriesToYAML([]ProxyEntry{proxy})
	raw, err := yaml.Marshal(map[string]interface{}{"proxies": emitted})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(decoded.Proxies) != 1 {
		t.Fatalf("proxies: %d", len(decoded.Proxies))
	}
	got, _ := decoded.Proxies[0]["ca"].(string)
	if got != testCACert {
		t.Fatalf("ca changed across round-trip:\n got %q\nwant %q", got, testCACert)
	}
	if decoded.Proxies[0]["type"] != "openvpn" {
		t.Fatalf("type = %v", decoded.Proxies[0]["type"])
	}
	peerInfo, ok := decoded.Proxies[0]["peer-info"].(map[string]interface{})
	if !ok || peerInfo["IV_HWADDR"] != "52:54:00:ff:72:87" {
		t.Fatalf("peer-info lost: %#v", decoded.Proxies[0]["peer-info"])
	}
}

// The API surface: an openvpn outbound must be accepted by POST and must reach
// the generated config with its inline blocks intact.
func TestServerOutboundOpenVPNPersistsInlineBlocks(t *testing.T) {
	db, request := outboundTestAPI(t)
	body := fmt.Sprintf(`{"proxy":{"name":"ovpn","type":"openvpn","server":"vpn.example.com","port":1194,"ca":%s,"username":"user","password":"pass","proto":"udp","udp":true,"tls-auth":%s},"enabled":true}`,
		jsonString(testCACert), jsonString(testStaticKey))
	request("POST", "/config/server-outbounds", body, 201)
	cfg := generatedOutboundConfig(t, db)
	proxies := cfg["proxies"].([]interface{})
	if len(proxies) != 1 {
		t.Fatalf("proxies: %d", len(proxies))
	}
	proxy := proxies[0].(map[string]interface{})
	if proxy["type"] != "openvpn" || proxy["ca"] != testCACert {
		t.Fatalf("openvpn outbound mangled: %#v", proxy)
	}
	if proxy["tls-auth"] != testStaticKey {
		t.Fatalf("tls-auth lost: %#v", proxy["tls-auth"])
	}
}

func TestServerOutboundOpenVPNRejectsInvalidAuth(t *testing.T) {
	_, request := outboundTestAPI(t)
	body := `{"proxy":{"name":"ovpn","type":"openvpn","server":"vpn.example.com","port":1194,"ca":` +
		jsonString(testCACert) + `},"enabled":true}`
	got := string(request("POST", "/config/server-outbounds", body, 400))
	if !strings.Contains(got, "requires either cert+key or username") {
		t.Fatalf("unexpected error body: %s", got)
	}
}

func jsonString(value string) string {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(raw)
}
