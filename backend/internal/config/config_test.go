package config

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsMihomoListenerProtocol(t *testing.T) {
	supported := []string{
		"shadowsocks", "snell", "vmess", "vless", "trojan", "hysteria2", "hysteria2-realm",
		"tuic", "tuic-v4", "tuic-v5", "shadowquic", "anytls", "mieru", "sudoku", "trusttunnel",
		"naive", "tsubasa", "http", "socks", "mixed", "tunnel",
	}
	for _, protocol := range supported {
		if !IsMihomoListenerProtocol(protocol) {
			t.Errorf("expected %q to be supported", protocol)
		}
	}
}

func TestIsMihomoListenerProtocolRejectsInboundOnlyTypes(t *testing.T) {
	rejected := []string{"tproxy", "redir", "tun", "wireguard", ""}
	for _, protocol := range rejected {
		if IsMihomoListenerProtocol(protocol) {
			t.Errorf("expected %q to be rejected", protocol)
		}
	}
}

func TestValidateRejectsDefaultSecrets(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Port: 8080},
		Database: DatabaseConfig{Path: "test.db"},
		JWT:      JWTConfig{Secret: DefaultJWTSecret},
		Security: SecurityConfig{CredentialKey: "a-unique-credential-key-that-is-long-enough"},
	}
	if err := Validate(cfg); err == nil {
		t.Fatal("expected default JWT secret to be rejected")
	}

	cfg.JWT.Secret = "a-unique-jwt-secret-that-is-long-enough"
	cfg.Security.CredentialKey = DefaultCredentialKey
	if err := Validate(cfg); err == nil {
		t.Fatal("expected default credential key to be rejected")
	}
}

func TestValidateAcceptsSecureConfig(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Port: 8080},
		Database: DatabaseConfig{Path: "test.db"},
		JWT:      JWTConfig{Secret: "a-unique-jwt-secret-that-is-long-enough"},
		Security: SecurityConfig{CredentialKey: "a-unique-credential-key-that-is-long-enough"},
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("expected secure config to pass validation: %v", err)
	}
}

func TestControllerOverrideRemainsLocal(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Port: 8080}, Database: DatabaseConfig{Path: "test.db"},
		JWT:      JWTConfig{Secret: "a-unique-jwt-secret-that-is-long-enough"},
		Security: SecurityConfig{CredentialKey: "a-unique-credential-key-that-is-long-enough"},
	}
	for _, address := range []string{"0.0.0.0:9090", "198.51.100.1:9090", "127.0.0.1:0", "127.0.0.1:65536", "localhost:9090"} {
		t.Setenv("THREE_M_UI_MIHOMO_CONTROLLER", address)
		if err := Validate(cfg); err == nil {
			t.Errorf("accepted invalid controller %s", address)
		}
	}
	for _, address := range []string{"127.0.0.1:9099", "[::1]:9099"} {
		t.Setenv("THREE_M_UI_MIHOMO_CONTROLLER", address)
		if err := Validate(cfg); err != nil {
			t.Errorf("rejected loopback controller: %v", err)
		}
	}
}

func TestGetSubscriptionURLUsesSharedConfiguration(t *testing.T) {
	t.Setenv("PUBLIC_URL", "")
	cfg := &Config{Server: ServerConfig{PublicURL: "https://panel.example", SubPath: "/custom/sub"}}
	req := httptest.NewRequest("GET", "http://internal.example/", nil)
	if got := GetSubscriptionURL(cfg, req, "token/a", " Clash "); got != "https://panel.example/custom/sub/token%2Fa?target=clash" {
		t.Fatal(got)
	}
	t.Setenv("PUBLIC_URL", "https://public.example/")
	if got := GetSubscriptionURL(cfg, req, "abc", ""); got != "https://public.example/custom/sub/abc" {
		t.Fatal(got)
	}
	t.Setenv("PUBLIC_URL", "")
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := GetSubscriptionURL(nil, req, "abc", ""); got != "https://internal.example/api/v1/client/sub/abc" {
		t.Fatal(got)
	}
}

func TestNormalizeWebPath(t *testing.T) {
	cases := map[string]string{
		"": "", "/": "", "/secret": "/secret", "secret": "/secret", "/secret/": "/secret",
	}
	for in, want := range cases {
		if got := NormalizeWebPath(in); got != want {
			t.Fatalf("NormalizeWebPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRandomPanelPathIsRandomAndWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		p := randomPanelPath()
		if len(p) != 33 { // "/" + 32 lowercase hex chars
			t.Fatalf("randomPanelPath() = %q, unexpected length", p)
		}
		if p[0] != '/' {
			t.Fatalf("randomPanelPath() = %q, must start with /", p)
		}
		for _, c := range p[1:] {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				t.Fatalf("randomPanelPath() = %q, non-hex char %q", p, c)
			}
		}
		if seen[p] {
			t.Fatalf("collision, randomPanelPath() is not random: %q", p)
		}
		seen[p] = true
	}
}

func TestPublicBaseURLHandlesDomainAndPort(t *testing.T) {
	t.Setenv("PUBLIC_URL", "")
	newReq := func(host, proto string, useTLS bool) *http.Request {
		req := httptest.NewRequest("GET", "http://"+host+"/share?user=1", nil)
		req.Host = host
		if proto != "" {
			req.Header.Set("X-Forwarded-Proto", proto)
		}
		if useTLS {
			req.TLS = &tls.ConnectionState{}
		}
		return req
	}
	cases := []struct {
		name      string
		publicURL string
		req       *http.Request
		want      string
	}{
		{
			name:      "bare domain inherits request scheme and port",
			publicURL: "hkbn.example.com",
			req:       newReq("hkbn.example.com:25555", "", false),
			want:      "http://hkbn.example.com:25555",
		},
		{
			name:      "bare domain with port keeps port and infers scheme",
			publicURL: "hkbn.example.com:25555",
			req:       newReq("hkbn.example.com:25555", "https", false),
			want:      "https://hkbn.example.com:25555",
		},
		{
			name:      "explicit https without port inherits non-default request port",
			publicURL: "https://hkbn.example.com",
			req:       newReq("hkbn.example.com:25555", "https", false),
			want:      "https://hkbn.example.com:25555",
		},
		{
			name:      "different public host does not inherit internal request port",
			publicURL: "https://panel.example.com",
			req:       newReq("127.0.0.1:8080", "", false),
			want:      "https://panel.example.com",
		},
		{
			name:      "explicit public url with port is preserved",
			publicURL: "https://panel.example.com:8443/",
			req:       newReq("127.0.0.1:8080", "", false),
			want:      "https://panel.example.com:8443",
		},
		{
			name:      "no public url falls back to request host including port",
			publicURL: "",
			req:       newReq("hkbn.example.com:25555", "https", false),
			want:      "https://hkbn.example.com:25555",
		},
		{
			name:      "ipv6 host with port",
			publicURL: "[2001:db8::1]:8443",
			req:       newReq("127.0.0.1:8080", "", false),
			want:      "http://[2001:db8::1]:8443",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Server: ServerConfig{PublicURL: tc.publicURL}}
			if got := PublicBaseURL(cfg, tc.req); got != tc.want {
				t.Fatalf("PublicBaseURL = %q, want %q", got, tc.want)
			}
		})
	}

	cfg := &Config{Server: ServerConfig{PublicURL: "hkbn.example.com"}}
	req := newReq("hkbn.example.com:25555", "", false)
	if got := GetSubscriptionURL(cfg, req, "tok", "clash"); got != "http://hkbn.example.com:25555/api/v1/client/sub/tok?target=clash" {
		t.Fatalf("GetSubscriptionURL = %q", got)
	}
}

func TestNormalizePublicURLRejectsMalformedInput(t *testing.T) {
	req := httptest.NewRequest("GET", "http://panel.example.com:25555/", nil)
	for _, raw := range []string{"https://", "http://exa mple.com", "ftp://panel.example.com", "https://panel.example.com:99999"} {
		if got, err := NormalizePublicURL(raw, req); err == nil {
			t.Errorf("NormalizePublicURL(%q) accepted as %q", raw, got)
		}
	}
	if got, err := NormalizePublicURL("  ", req); err != nil || got != "" {
		t.Errorf("empty public_url should clear: got=%q err=%v", got, err)
	}
}
