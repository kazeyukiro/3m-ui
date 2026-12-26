package certutil

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGenerateSelfSignedWithValidityCustomSAN(t *testing.T) {
	cert, key, err := GenerateSelfSignedWithValidity(
		"custom.example.com", 30*24*time.Hour, "alt.example.com", "203.0.113.10",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(key, "BEGIN EC PRIVATE KEY") {
		t.Fatal("expected ECDSA private key PEM")
	}
	info := InspectCertPEM(cert)
	if !info.Valid || !info.PanelSelfSigned || !info.SelfSigned {
		t.Fatalf("unexpected cert info: %+v", info)
	}
	if info.CommonName != "custom.example.com" {
		t.Fatalf("CN=%q", info.CommonName)
	}
	for _, want := range []string{"custom.example.com", "alt.example.com", "localhost"} {
		if !slices.Contains(info.DNSNames, want) {
			t.Fatalf("missing DNS SAN %q in %v", want, info.DNSNames)
		}
	}
	if !slices.Contains(info.IPAddresses, "203.0.113.10") {
		t.Fatalf("missing IP SAN in %v", info.IPAddresses)
	}
	if info.ValidityDays != 30 {
		t.Fatalf("validity_days=%d, want 30", info.ValidityDays)
	}
	// Custom certs stay detectable by the existing panel-self-signed logic.
	if !IsPanelSelfSignedPEM(cert) || !ShouldSkipCertVerify(map[string]interface{}{"certificate": cert}) {
		t.Fatal("custom panel cert must remain recognizable as panel self-signed")
	}
}

func TestGenerateSelfSignedWithValidityRejectsInvalid(t *testing.T) {
	cases := []struct {
		name     string
		primary  string
		validity time.Duration
		hosts    []string
	}{
		{"too long", "a.example.com", 399 * 24 * time.Hour, nil},
		{"zero validity", "a.example.com", 0, nil},
		{"bad primary", "bad host!.example", 30 * 24 * time.Hour, nil},
		{"wildcard", "a.example.com", 30 * 24 * time.Hour, []string{"*.example.com"}},
		{"bad extra host", "a.example.com", 30 * 24 * time.Hour, []string{"not_a_host"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateSelfSignedWithValidity(tc.primary, tc.validity, tc.hosts...); err == nil {
				t.Fatalf("expected error for %+v", tc)
			}
		})
	}
}

func TestInspectCertPEMInvalid(t *testing.T) {
	if info := InspectCertPEM(""); info.Valid || info.Error == "" {
		t.Fatalf("expected invalid info with error, got %+v", info)
	}
	if info := InspectCertPEM("not a pem"); info.Valid {
		t.Fatalf("expected invalid info, got %+v", info)
	}
}
