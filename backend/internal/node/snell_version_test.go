package node

import (
	"encoding/json"
	"strings"
	"testing"
)

// Listener configs come from JSON, so `version` is float64 at runtime. The
// share URI used to read it with a string-only helper and silently fell back
// to 4, which also made the Loon/Surge rows (they read the URI) report v4 for
// v5 and v6 nodes.
func TestSnellURIsCarryConfiguredVersion(t *testing.T) {
	cases := []struct {
		name    string
		version interface{}
		want    string
	}{
		{"json number", float64(5), "version=5"},
		{"int", 5, "version=5"},
		{"int64", int64(6), "version=6"},
		{"json.Number", json.Number("5"), "version=5"},
		{"string", "5", "version=5"},
		{"missing", nil, "version=4"},
		{"empty string", "", "version=4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := map[string]interface{}{"psk": "abcdefghijkl"}
			if tc.version != nil {
				cfg["version"] = tc.version
			}
			uris, err := snellURIs("s", "1.2.3.4", "443", cfg)
			if err != nil {
				t.Fatal(err)
			}
			if len(uris) != 1 || !strings.Contains(uris[0], tc.want) {
				t.Fatalf("snell URI must carry %s, got %v", tc.want, uris)
			}
			if tc.want == "version=4" && !strings.Contains(uris[0], "version=4") {
				t.Fatalf("missing version must default to 4, got %v", uris)
			}
		})
	}
}

// v5 with obfs: the version and the obfs fields have to survive together.
func TestSnellURIsV5WithObfs(t *testing.T) {
	uris, err := snellURIs("s", "1.2.3.4", "443", map[string]interface{}{
		"psk":       "abcdefghijkl",
		"version":   float64(5),
		"obfs-opts": map[string]interface{}{"mode": "http", "host": "cdn.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := uris[0]
	for _, want := range []string{"version=5", "obfs=http", "obfs-host=cdn.example.com"} {
		if !strings.Contains(got, want) {
			t.Fatalf("snell v5 URI missing %q: %s", want, got)
		}
	}
}
