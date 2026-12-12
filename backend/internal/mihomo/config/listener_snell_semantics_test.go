package config_test

import (
	"strings"
	"testing"

	mihomoConfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
)

func TestSnellListenerSemantics(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	for _, tc := range []struct {
		name string
		raw  string
		ok   bool
	}{
		{"v4 default", `{"psk":"secret","version":4}`, true},
		{"omitted version is v4", `{"psk":"secret"}`, true},
		{"v4 with mode", `{"psk":"secret","version":4,"mode":"default"}`, false},
		{"v4 obfs", `{"psk":"secret","version":4,"obfs-opts":{"mode":"http","host":"bing.com"}}`, true},
		{"v4 bad obfs", `{"psk":"secret","version":4,"obfs-opts":{"mode":"quic","host":"bing.com"}}`, false},
		{"v6 psk 12", `{"psk":"` + long(12) + `","version":6}`, true},
		{"v6 psk 255", `{"psk":"` + long(255) + `","version":6}`, true},
		{"v6 psk 11", `{"psk":"` + long(11) + `","version":6}`, false},
		{"v6 psk 256", `{"psk":"` + long(256) + `","version":6}`, false},
		{"v6 mode", `{"psk":"` + long(12) + `","version":6,"mode":"unsafe-raw"}`, true},
		{"v6 bad mode", `{"psk":"` + long(12) + `","version":6,"mode":"fast"}`, false},
		{"v6 obfs", `{"psk":"` + long(12) + `","version":6,"obfs-opts":{"mode":"tls","host":"bing.com"}}`, false},
		{"missing psk", `{"version":4}`, false},
		{"version out of range", `{"psk":"secret","version":7}`, false},
		{"wrapper ok", `{"psk":"secret","version":4,"shadow-tls":{"enable":true,"version":3,"password":"p","handshake":{"dest":"a:443"}}}`, true},
		{"two wrappers", `{"psk":"secret","version":4,"shadow-tls":{"enable":true},"res-tls":{"enable":true}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := mihomoConfig.ValidateListenerConfig("snell", tc.raw)
			if tc.ok && err != nil {
				t.Fatalf("expected valid, got %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}
