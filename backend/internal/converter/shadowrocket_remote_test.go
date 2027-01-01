package converter

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestShadowrocketRemoteMirrorMultipleProxies(t *testing.T) {
	security.InitCredentialKey("test-secret")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&models.User{}, &models.Listener{}, &models.ListenerUser{},
		&models.ProxyUser{}, &models.AccessToken{},
		&models.RemoteServer{}, &models.RemoteNodeMirror{}, &models.ProxyUserRemoteNode{},
	); err != nil {
		t.Fatal(err)
	}
	must := func(v interface{}) {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	pu := models.ProxyUser{Username: "alice", UUID: "11111111-1111-1111-1111-111111111111", SubToken: "test-remote-multi", Enabled: true}
	must(&pu)
	server := models.RemoteServer{Name: "remote", BaseURL: "http://remote.example.com", Enabled: true}
	must(&server)

	clientYAML := `proxies:
  - name: alice
    type: trojan
    server: remote.example.com
    port: 443
    password: alice
    tls: true
    sni: remote.example.com
  - name: bob
    type: trusttunnel
    server: remote.example.com
    port: 8443
    username: bob
    password: secret
    tls: true
    sni: remote.example.com
`
	m := models.RemoteNodeMirror{
		RemoteServerID: server.ID, RemoteNodeID: 1, Name: "remote",
		Protocol: "trojan", Enabled: true, ClientYAML: clientYAML,
	}
	must(&m)
	must(&models.ProxyUserRemoteNode{ProxyUserID: pu.ID, RemoteNodeMirrorID: m.ID})

	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/sub/test?target=shadowrocket", nil)
	raw, err := GenerateUserShadowrocketSubscription(db, pu, req)
	if err != nil {
		t.Fatal(err)
	}
	proxies := parseShadowrocketYAML(t, raw)
	if len(proxies) != 2 {
		t.Fatalf("got %d remote proxies, want 2:\n%s", len(proxies), raw)
	}
	if proxies[0]["name"] != "R1-alice" || proxies[1]["name"] != "R1-bob" {
		t.Fatalf("unexpected remote proxy names: %#v, %#v", proxies[0]["name"], proxies[1]["name"])
	}
	if _, hasTLS := proxies[1]["tls"]; hasTLS {
		t.Fatalf("trusttunnel tls should be stripped in shadowrocket YAML: %#v", proxies[1])
	}
}
