package listener

import "testing"

// Quick create and the create dialog have to seed the same REALITY target.
// The dialog seeds www.un.org:443 (Listeners.tsx), and autofillReality derives
// server-names from dest when the form leaves them empty.
func TestQuickCreateRealityTargetMatchesDialogDefault(t *testing.T) {
	for _, protocol := range []string{"vless", "vmess", "trojan"} {
		cfg := SeedQuickConfig(protocol)
		reality, _ := cfg["reality-config"].(map[string]interface{})
		if reality == nil {
			t.Fatalf("%s: no reality-config seeded", protocol)
		}
		if got := reality["dest"]; got != "www.un.org:443" {
			t.Errorf("%s: dest = %v, want www.un.org:443", protocol, got)
		}
		names, _ := reality["server-names"].([]string)
		if len(names) != 1 || names[0] != "www.un.org" {
			t.Errorf("%s: server-names = %v, want [www.un.org]", protocol, names)
		}
	}
}
