package converter

import (
	"encoding/json"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestNaiveSelfSignedExportUsesCertIdentityForSNI(t *testing.T) {
	certPEM, keyPEM, err := certutil.GenerateSelfSigned("localhost")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]interface{}{
		"network":     []string{"udp"},
		"certificate": certPEM,
		"private-key": keyPEM,
		"users":       []map[string]string{{"username": "u", "password": "p"}},
	})
	l := models.Listener{Name: "naive-quic", Protocol: "naive", Port: "10443", Config: string(raw)}
	out, err := listenerToProxies(l, "127.0.0.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := out[0]
	// Naive verifies hostname against sni and has no skip-cert-verify field;
	// sni must be the certificate's SAN identity ("localhost"), not the bare IP.
	if p["sni"] != "localhost" {
		t.Fatalf("naive sni = %v, want localhost (cert SAN)", p["sni"])
	}
	if p["protocol"] != "quic" {
		t.Fatalf("naive protocol = %v, want quic", p["protocol"])
	}
	if _, ok := p["ca"].(string); !ok {
		t.Fatalf("self-signed naive export should pin ca PEM: %#v", p)
	}

	// An AccessSNI that does not match the certificate SAN is rejected by
	// ResolveClientSNI, so the exported sni falls back to the certificate
	// identity ("localhost") instead of breaking TLS verification.
	l2 := models.Listener{Name: "naive-quic-2", Protocol: "naive", Port: "10444", Config: string(raw), AccessSNI: "override.example.com"}
	out2, err := listenerToProxies(l2, "127.0.0.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := out2[0]["sni"]; got != "localhost" {
		t.Fatalf("mismatched AccessSNI sni = %v, want localhost (cert SAN)", got)
	}

	// A certificate issued for the pinned domain keeps the matching domain SNI.
	domainCert, domainKey, err := certutil.GenerateSelfSigned("naive.example.com")
	if err != nil {
		t.Fatal(err)
	}
	rawDomain, _ := json.Marshal(map[string]interface{}{
		"network":     []string{"udp"},
		"certificate": domainCert,
		"private-key": domainKey,
		"users":       []map[string]string{{"username": "u", "password": "p"}},
	})
	l3 := models.Listener{Name: "naive-quic-3", Protocol: "naive", Port: "10445", Config: string(rawDomain), AccessSNI: "naive.example.com"}
	out3, err := listenerToProxies(l3, "127.0.0.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := out3[0]["sni"]; got != "naive.example.com" {
		t.Fatalf("matching domain sni = %v, want naive.example.com", got)
	}
}
