package converter

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

// A port range cannot be represented by the integer "port" field that Clash,
// Mihomo and sing-box require. Emitting it as a string used to make the whole
// subscription unparsable; the export must refuse the node instead.
func TestListenerToProxiesRejectsPortRange(t *testing.T) {
	l := models.Listener{
		Name:     "range-port",
		Protocol: "shadowsocks",
		Port:     "10000-20000",
		Config:   `{"cipher":"aes-128-gcm","password":"secret"}`,
	}
	_, err := listenerToProxies(l, "example.com", nil)
	if err == nil {
		t.Fatal("expected a port range to be rejected")
	}
	if !strings.Contains(err.Error(), "not a single usable port") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A single port keeps working and is emitted as a JSON/YAML number, not a string.
func TestListenerToProxiesEmitsNumericPort(t *testing.T) {
	l := models.Listener{
		Name:     "single-port",
		Protocol: "shadowsocks",
		Port:     "8443",
		Config:   `{"cipher":"aes-128-gcm","password":"secret"}`,
	}
	proxies, err := listenerToProxies(l, "example.com", nil)
	if err != nil {
		t.Fatalf("single port rejected: %v", err)
	}
	if len(proxies) == 0 {
		t.Fatal("no proxy generated")
	}
	port, ok := proxies[0]["port"].(int)
	if !ok {
		t.Fatalf("port is %T, want int", proxies[0]["port"])
	}
	if port != 8443 {
		t.Fatalf("port = %d, want 8443", port)
	}
}

// public_port overrides a ranged listen port, which is the documented way to
// export a multi-port listener to clients.
func TestListenerToProxiesRangeUsesPublicPort(t *testing.T) {
	l := models.Listener{
		Name:       "range-with-public",
		Protocol:   "shadowsocks",
		Port:       "10000-20000",
		PublicPort: "20001",
		Config:     `{"cipher":"aes-128-gcm","password":"secret"}`,
	}
	proxies, err := listenerToProxies(l, "example.com", nil)
	if err != nil {
		t.Fatalf("public_port should allow export: %v", err)
	}
	if len(proxies) == 0 {
		t.Fatal("no proxy generated")
	}
	if port, ok := proxies[0]["port"].(int); !ok || port != 20001 {
		t.Fatalf("port = %v (%T), want 20001", proxies[0]["port"], proxies[0]["port"])
	}
}
