package converter

import (
	"strings"
	"testing"
)

// The Apple subscriptions render from the share URI, so a link that lost the
// numeric `version` also produced version=4 rows. Keep both sides in step.
func TestSnellVersionFromShareURIReachesAppleRows(t *testing.T) {
	n, err := parseShareURI("snell://example.com:443?psk=abcdefghijkl&version=5&obfs=http&obfs-host=cdn.example.com#s")
	if err != nil {
		t.Fatal(err)
	}
	loon := renderLoonNode(n)
	for _, want := range []string{"version=5", "obfs=http", "obfs-host=cdn.example.com"} {
		if !strings.Contains(loon, want) {
			t.Fatalf("Loon Snell row missing %q: %s", want, loon)
		}
	}
	surge := renderSurgeNode(n)
	for _, want := range []string{"version=5", "obfs=http", "obfs-host=cdn.example.com"} {
		if !strings.Contains(surge, want) {
			t.Fatalf("Surge Snell row missing %q: %s", want, surge)
		}
	}
}

// A link without a version keeps the documented default.
func TestSnellMissingVersionDefaultsToFour(t *testing.T) {
	n, err := parseShareURI("snell://example.com:443?psk=abcdefghijkl#s")
	if err != nil {
		t.Fatal(err)
	}
	if line := renderLoonNode(n); !strings.Contains(line, "version=4") {
		t.Fatalf("Loon default version must stay 4: %s", line)
	}
}
