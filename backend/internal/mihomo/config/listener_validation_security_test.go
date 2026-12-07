package config

import (
	"strings"
	"testing"
)

func TestValidateListenerConfigRejectsUnknownNestedField(t *testing.T) {
	raw := `{"reality-config":{"private-key":"secret","unknown":"value"}}`
	if err := ValidateListenerConfig("vless", raw); err == nil {
		t.Fatal("expected unknown nested field to be rejected")
	}
}

func TestValidateListenerConfigRejectsNestedScalar(t *testing.T) {
	raw := `{"reality-config":"not-an-object"}`
	if err := ValidateListenerConfig("vless", raw); err == nil {
		t.Fatal("expected nested object type violation to be rejected")
	}
}

func TestValidateListenerConfigAcceptsDeepNestedField(t *testing.T) {
	raw := `{"reality-config":{"limit-fallback-upload":{"after-bytes":1024}}}`
	if err := ValidateListenerConfig("vless", raw); err != nil {
		t.Fatalf("expected valid deep nested field, got %v", err)
	}
}

// The rejection stays exact but must explain the common case: a certificate
// pasted into a protocol whose listener has no TLS fields at all.
func TestValidateListenerConfigExplainsCertificateRejection(t *testing.T) {
	cases := []struct {
		protocol string
		want     string
	}{
		{"shadowquic", "jls-upstream.addr"},
		{"shadowsocks", "shadow-tls"},
		{"mieru", "no TLS certificate field"},
	}
	for _, tc := range cases {
		err := ValidateListenerConfig(tc.protocol, `{"certificate":"-----BEGIN CERTIFICATE-----","private-key":"-----BEGIN PRIVATE KEY-----"}`)
		if err == nil {
			t.Fatalf("%s: expected certificate fields to be rejected", tc.protocol)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: hint missing %q in %q", tc.protocol, tc.want, err.Error())
		}
	}
}
