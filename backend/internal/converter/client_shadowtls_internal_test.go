package converter

import (
	"strings"
	"testing"
)

// Loon only implements the ShadowTLS wrapper for Shadowsocks. VMess, VLESS,
// Trojan, AnyTLS and Snell have no working parameters: rendering them anyway
// yields a policy line that imports and then fails to authenticate, so each
// must degrade to a comment.
func TestLoonShadowTLSUnsupportedProtocolsAreSkipped(t *testing.T) {
	uris := []string{
		"vmess://eyJ2IjoiMiIsInBzIjoidm1lc3Mtc3QiLCJhZGQiOiJleGFtcGxlLmNvbSIsInBvcnQiOiI0NDMiLCJpZCI6IjExMTExMTExLTExMTEtMTExMS0xMTExLTExMTExMTExMTExMSIsIm5ldCI6InRjcCIsInRscyI6InRscyIsInNoYWRvdy10bHMtcGFzc3dvcmQiOiJzdHB3Iiwic2hhZG93LXRscy1zbmkiOiJ3d3cuYXBwbGUuY29tIiwic2hhZG93LXRscy12ZXJzaW9uIjoiMyJ9",
		"vless://11111111-1111-1111-1111-111111111111@example.com:443?security=tls&type=tcp&shadow-tls-password=stpw&shadow-tls-sni=www.apple.com&shadow-tls-version=3#vless-st",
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

// Loon documents shadow-tls-version 2 or 3 only. A v1 listener still has a
// valid SS/shadow-tls pair on the server, but no Loon representation, so it
// must degrade instead of emitting version=1.
func TestLoonShadowTLSV1IsSkipped(t *testing.T) {
	n, err := parseShareURI("ss://YWVzLTEyOC1nY206cHc=@ss.example.com:443?plugin=shadow-tls%3Bhost%3Dwww.apple.com%3Bpassword%3Dstpw%3Bversion%3D1#ss-st-v1")
	if err != nil {
		t.Fatal(err)
	}
	msg, skip := loonSkipMsg(n)
	if !skip || !strings.Contains(msg, "version 2 / 3") {
		t.Fatalf("v1 should be skipped, got (%q, %v)", msg, skip)
	}
	if line := renderLoonNode(n); line != "" {
		t.Fatalf("v1 must not render a policy line: %s", line)
	}
}
