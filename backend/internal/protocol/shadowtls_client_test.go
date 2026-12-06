package protocol

import "testing"

func TestShadowTLSVersionAcceptsStoredShapes(t *testing.T) {
	cases := []struct {
		name string
		raw  interface{}
		want int
	}{
		{"missing", nil, 3},
		{"json number", float64(2), 2},
		{"json float", float64(3), 3},
		{"int", 3, 3},
		{"string", "2", 2},
		{"empty string", "", 3},
		{"zero", float64(0), 3},
	}
	for _, tc := range cases {
		if got := ShadowTLSVersion(tc.raw); got != tc.want {
			t.Fatalf("%s: ShadowTLSVersion(%v) = %d, want %d", tc.name, tc.raw, got, tc.want)
		}
	}
}

func TestShadowTLSClientSecretResolvesPerUser(t *testing.T) {
	users := []ShadowTLSUser{
		{Name: "alice", Password: "st-alice"},
		{Name: "bob", Password: "st-bob"},
	}
	if got := ShadowTLSClientSecret(3, "listener", users, "bob"); got != "st-bob" {
		t.Fatalf("v3 bob = %q, want st-bob", got)
	}
	if got := ShadowTLSClientSecret(3, "listener", users, "carol"); got != "st-alice" {
		t.Fatalf("v3 unknown user must fall back to the first entry, got %q", got)
	}
	// v1/v2 authenticate with the listener-wide password even when a users
	// table exists.
	if got := ShadowTLSClientSecret(2, "listener", users, "bob"); got != "listener" {
		t.Fatalf("v2 = %q, want listener", got)
	}
}

func TestShadowTLSClientParamsReadsNumericFields(t *testing.T) {
	cfg := map[string]interface{}{
		"shadow-tls": map[string]interface{}{
			"enable":  true,
			"version": float64(3),
			"users": []interface{}{
				map[string]interface{}{"name": "alice", "password": "st-alice"},
			},
			"handshake": map[string]interface{}{"dest": "www.apple.com:443"},
		},
	}
	params := ShadowTLSClientParams(cfg, "alice")
	if params["shadow-tls-password"] != "st-alice" {
		t.Fatalf("password = %q", params["shadow-tls-password"])
	}
	if params["shadow-tls-version"] != "3" {
		t.Fatalf("version = %q, want 3", params["shadow-tls-version"])
	}
	if params["shadow-tls-sni"] != "www.apple.com" {
		t.Fatalf("sni = %q", params["shadow-tls-sni"])
	}
	if got := ShadowTLSClientParams(cfg, "nobody")["shadow-tls-password"]; got != "st-alice" {
		t.Fatalf("single-entry fallback = %q", got)
	}
	if ShadowTLSClientParams(map[string]interface{}{"shadow-tls": map[string]interface{}{"enable": false}}, "alice") != nil {
		t.Fatal("disabled wrapper must produce no params")
	}
}
