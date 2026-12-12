package listener

import "testing"

// The official Snell listener documents udp: true as the default (UDP over TCP
// tunnel). The quick-create path has no form, so it has to seed the same value.
func TestQuickCreateUDPDefaults(t *testing.T) {
	for _, tc := range []struct {
		protocol string
		want     bool
	}{
		{"snell", true},
		{"shadowsocks", true},
		{"vmess", false},
		{"vless", false},
	} {
		if got := protocolDefaultUDP(tc.protocol); got != tc.want {
			t.Errorf("%s: udp default = %v, want %v", tc.protocol, got, tc.want)
		}
	}
}
