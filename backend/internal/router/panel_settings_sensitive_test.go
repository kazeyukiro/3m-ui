package router

import "testing"

// The WARP account blob holds the WireGuard private key and the Cloudflare
// access token. Its column name contains none of the generic keywords
// (token/key/secret), so it used to be returned verbatim by GET
// /api/v1/panel-settings while system.WARPAccount.View() redacted it.
func TestWARPSettingIsSensitive(t *testing.T) {
	for _, key := range []string{"warp-account", "warp_account", " WARp-ACCOUNT "} {
		if !isSensitiveSettingKey(key) {
			t.Fatalf("%q must be treated as sensitive", key)
		}
	}
	// A non-secret key must still be readable.
	if isSensitiveSettingKey("traffic_reset_day") {
		t.Fatal("traffic_reset_day should not be filtered")
	}
}
