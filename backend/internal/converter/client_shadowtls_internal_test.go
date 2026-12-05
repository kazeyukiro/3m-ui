package converter

import (
	"strings"
	"testing"
)

// Loon has no ShadowTLS arguments for Trojan/AnyTLS/Snell. Rendering the node
// without the wrapper silently breaks it, so it must degrade to a comment.
func TestLoonShadowTLSUnsupportedProtocolsAreSkipped(t *testing.T) {
	uris := []string{
		"trojan://tp@example.com:443?shadow-tls-password=stpw&shadow-tls-sni=www.apple.com&shadow-tls-version=3#trojan-st",
		"anytls://tp@example.com:443?shadow-tls-password=stpw&shadow-tls-sni=www.apple.com&shadow-tls-version=3#anytls-st",
		"snell://example.com:443?psk=psk&shadow-tls-password=stpw&shadow-tls-sni=www.apple.com&shadow-tls-version=3#snell-st",
	}
	for _, uri := range uris {
		n, err := parseShareURI(uri)
		if err != nil {
			t.Fatalf("parse %s: %v", uri, err)
		}
		msg, skip := loonSkipMsg(n)
		if !skip || !strings.Contains(msg, "ShadowTLS") {
			t.Fatalf("%s should be skipped for ShadowTLS, got (%q, %v)", n.Protocol, msg, skip)
		}
		if line := renderLoonNode(n); line != "" {
			t.Fatalf("%s must not render a policy line: %s", n.Protocol, line)
		}
	}
}

// SS + ShadowTLS is carried by the SIP003 plugin string, and must be parsed
// before loonSSPlugin treats the segments as simple-obfs keys.
func TestLoonSSShadowTLSFromPlugin(t *testing.T) {
	n, err := parseShareURI("ss://YWVzLTEyOC1nY206cHc=@ss.example.com:443?plugin=shadow-tls%3Bhost%3Dwww.apple.com%3Bpassword%3Dstpw%3Bversion%3D3#ss-st")
	if err != nil {
		t.Fatal(err)
	}
	line := renderLoonNode(n)
	for _, want := range []string{`shadow-tls-password="stpw"`, "shadow-tls-sni=www.apple.com", "shadow-tls-version=3"} {
		if !strings.Contains(line, want) {
			t.Fatalf("loon SS line missing %q: %s", want, line)
		}
	}
}
