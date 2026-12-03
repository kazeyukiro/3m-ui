package node

import (
	"net/url"
	"strings"
	"testing"
)

// ShadowQUIC single-node links must advertise the same SNI as the subscription:
// the JLS upstream target, not the server address.
func TestShadowQUICURIUsesJLSUpstreamSNI(t *testing.T) {
	cfg := map[string]interface{}{
		"users": []interface{}{map[string]interface{}{"username": "bob", "password": "secret"}},
		"jls-upstream": map[string]interface{}{
			"addr": "www.microsoft.com:443",
			"sni":  "www.microsoft.com",
		},
	}
	uris, err := shadowQUICURIs("sq", "203.0.113.10", "23022", cfg)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(uris[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("sni"); got != "www.microsoft.com" {
		t.Fatalf("sni=%q want www.microsoft.com (%s)", got, uris[0])
	}
	if _, ok := cfg["sni"]; ok {
		t.Fatal("export must not mutate the listener config")
	}
}

func TestShadowQUICURISNIFallsBackToUpstreamHost(t *testing.T) {
	cfg := map[string]interface{}{
		"users":        []interface{}{map[string]interface{}{"username": "bob", "password": "secret"}},
		"jls-upstream": map[string]interface{}{"addr": "example.org:443"},
	}
	uris, err := shadowQUICURIs("sq", "203.0.113.10", "23022", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(uris[0], "sni=example.org") {
		t.Fatalf("expected upstream host as SNI: %s", uris[0])
	}
}

func TestShadowQUICURIKeepsExplicitSNI(t *testing.T) {
	cfg := map[string]interface{}{
		"users":        []interface{}{map[string]interface{}{"username": "bob", "password": "secret"}},
		"sni":          "custom.example.net",
		"jls-upstream": map[string]interface{}{"addr": "example.org:443"},
	}
	uris, err := shadowQUICURIs("sq", "203.0.113.10", "23022", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(uris[0], "sni=custom.example.net") {
		t.Fatalf("explicit SNI must win: %s", uris[0])
	}
}
