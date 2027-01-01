package converter

import (
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func TestHysteria2WebRTCClientExportOmitsGeckoPacketSizes(t *testing.T) {
	listener := models.Listener{
		Name: "hy2-webrtc", Protocol: "hysteria2", Port: "443", Enabled: true,
		Config: `{"users":{"alice":"secret"},"obfs":"webrtc","obfs-password":"obfs-secret","obfs-min-packet-size":500,"obfs-max-packet-size":1200}`,
	}
	proxies, err := listenerToProxies(listener, "hy2.example.com", []user.Credential{{Username: "alice", Password: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 1 {
		t.Fatalf("proxies = %d", len(proxies))
	}
	p := proxies[0]
	if p["obfs"] != "webrtc" || p["obfs-password"] != "obfs-secret" {
		t.Fatalf("client proxy = %#v", p)
	}
	if _, ok := p["obfs-min-packet-size"]; ok {
		t.Fatalf("webrtc export leaked gecko min packet size: %#v", p)
	}
	if _, ok := p["obfs-max-packet-size"]; ok {
		t.Fatalf("webrtc export leaked gecko max packet size: %#v", p)
	}
}
