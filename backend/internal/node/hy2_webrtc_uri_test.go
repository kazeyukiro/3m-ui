package node

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestHysteria2WebRTCShareLink(t *testing.T) {
	listener := models.Listener{
		Name: "hy2-webrtc", Protocol: "hysteria2", Type: "hysteria2", Port: "443", Enabled: true,
		PublicHost: "hy2.example.com",
		Config:     `{"users":{"alice":"secret"},"certificate":"cert","private-key":"key","obfs":"webrtc","obfs-password":"obfs-secret"}`,
	}
	uris, err := ClientURIs(listener, "hy2.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(uris) == 0 {
		t.Fatal("expected a hysteria2 share link")
	}
	for _, uri := range uris {
		if !strings.Contains(uri, "obfs=webrtc") || !strings.Contains(uri, "obfs-password=obfs-secret") {
			t.Fatalf("share link missing webrtc obfs: %s", uri)
		}
	}
}
