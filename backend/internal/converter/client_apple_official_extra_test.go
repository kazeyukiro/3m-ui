package converter

import (
	"strings"
	"testing"
)

// These tests pin the four "official docs support it, code used to drop it"
// gaps against the CURRENT official manuals (fetched 2026-11-30):
//   nsloon.app/docs/Node  — Gecko, gRPC, Snell v4/v5, Mieru
//   manual.nssurge.com/policies/snell.html — Snell v1-v6
// Every field asserted below is transcribed from those pages; nothing is
// invented. Panel share-link forms are taken from node/uri_extended.go.

func TestParseShareURISnellMieru(t *testing.T) {
	s, err := parseShareURI("snell://snell.example.com:6162?psk=your-psk&version=4&obfs=http&obfs-host=www.example.com&obfs-uri=/&udp=1#Snell-HTTP")
	if err != nil {
		t.Fatalf("parse snell: %v", err)
	}
	if s.Protocol != "snell" || s.Password != "your-psk" || s.Host != "snell.example.com" || s.Port != "6162" {
		t.Fatalf("snell parsed wrong: %+v", s)
	}
	m, err := parseShareURI("mieru://alice:your-password@mieru.example.com:8443?traffic-pattern=CCoQARoE&udp=1#Mieru-UDP")
	if err != nil {
		t.Fatalf("parse mieru: %v", err)
	}
	if m.Protocol != "mieru" || m.User != "alice" || m.Password != "your-password" || m.Host != "mieru.example.com" {
		t.Fatalf("mieru parsed wrong: %+v", m)
	}
}

func TestLoonSnellOfficialExamples(t *testing.T) {
	// docs/Node: Snell-v4 = Snell,snell.example.com,6160,"your-psk",version=4
	v4, _ := parseShareURI("snell://snell.example.com:6160?psk=your-psk&version=4#Snell-v4")
	got := renderLoonNode(v4)
	for _, frag := range []string{`Snell-v4 = Snell,snell.example.com,6160,"your-psk"`, "version=4"} {
		if !strings.Contains(got, frag) {
			t.Fatalf("loon snell v4 missing %q: %s", frag, got)
		}
	}
	// docs/Node: Snell-HTTP has obfs=http, obfs-host, obfs-uri, udp=true
	httpLink, _ := parseShareURI("snell://snell.example.com:6162?psk=your-psk&version=4&obfs=http&obfs-host=www.example.com&obfs-uri=/&udp=1#Snell-HTTP")
	got = renderLoonNode(httpLink)
	for _, frag := range []string{"obfs=http", "obfs-host=www.example.com", "obfs-uri=/", "udp=true"} {
		if !strings.Contains(got, frag) {
			t.Fatalf("loon snell http missing %q: %s", frag, got)
		}
	}
	// Snell v5 with udp
	v5, _ := parseShareURI("snell://snell.example.com:6161?psk=your-psk&version=5&udp=1#Snell-v5")
	got = renderLoonNode(v5)
	if !strings.Contains(got, "version=5") || !strings.Contains(got, "udp=true") {
		t.Fatalf("loon snell v5 wrong: %s", got)
	}
	// Out-of-set version/obfs must degrade via skipMsg.
	bad, _ := parseShareURI("snell://h:443?psk=p&version=6#bad")
	if reason, skip := loonSkipMsg(bad); !skip || !strings.Contains(reason, "version") {
		t.Fatalf("loon snell v6 must degrade: skip=%v reason=%q", skip, reason)
	}
}

func TestLoonMieruOfficialExamples(t *testing.T) {
	// docs/Node: Mieru-TCP = mieru,mieru.example.com,8443,"alice","your-password"
	tcp, _ := parseShareURI("mieru://alice:your-password@mieru.example.com:8443#Mieru-TCP")
	got := renderLoonNode(tcp)
	for _, frag := range []string{`Mieru-TCP = mieru,mieru.example.com,8443,"alice","your-password"`} {
		if !strings.Contains(got, frag) {
			t.Fatalf("loon mieru missing %q: %s", frag, got)
		}
	}
	// Mieru-UDP with udp + traffic-pattern
	udp, _ := parseShareURI("mieru://alice:your-password@mieru.example.com:8443?traffic-pattern=CCoQARoECAEQAyIK&udp=1#Mieru-UDP")
	got = renderLoonNode(udp)
	for _, frag := range []string{"udp=true", "traffic-pattern=CCoQARoECAEQAyIK"} {
		if !strings.Contains(got, frag) {
			t.Fatalf("loon mieru udp missing %q: %s", frag, got)
		}
	}
	// Loon uses Mieru's TCP transport only; transport=udp degrades.
	udpTransport, _ := parseShareURI("mieru://alice:pw@mieru.example.com:8443?transport=udp#Mieru-UDPTransport")
	if reason, skip := loonSkipMsg(udpTransport); !skip || !strings.Contains(reason, "TCP") {
		t.Fatalf("loon mieru transport=udp must degrade: skip=%v reason=%q", skip, reason)
	}
}

func TestSurgeSnellOfficialExample(t *testing.T) {
	// policies/snell.html: Proxy-Snell = snell, 1.2.3.4, 8000, psk=password, version=4
	n, _ := parseShareURI("snell://1.2.3.4:8000?psk=password&version=4#Proxy-Snell")
	if reason, skip := surgeSkipMsg(n); skip {
		t.Fatalf("surge snell must not degrade: %s", reason)
	}
	got := renderSurgeNode(n)
	for _, frag := range []string{"Proxy-Snell = snell,1.2.3.4,8000", "psk=password", "version=4"} {
		if !strings.Contains(got, frag) {
			t.Fatalf("surge snell missing %q: %s", frag, got)
		}
	}
	// v4/v5 obfs is http only; tls is allowed only for v1-v3.
	v4tls, _ := parseShareURI("snell://h:443?psk=p&version=4&obfs=tls#v4tls")
	got = renderSurgeNode(v4tls)
	if strings.Contains(got, "obfs=tls") {
		t.Fatalf("surge snell v4 must not emit obfs=tls: %s", got)
	}
	// version out of 1-6 degrades.
	bad, _ := parseShareURI("snell://h:443?psk=p&version=9#bad")
	if reason, skip := surgeSkipMsg(bad); !skip || !strings.Contains(reason, "version") {
		t.Fatalf("surge snell version 9 must degrade: skip=%v reason=%q", skip, reason)
	}
}
