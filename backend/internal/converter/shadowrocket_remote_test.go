package converter

import (
	"encoding/base64"
	"encoding/json"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShadowrocketRemoteMirrorAdditionalURIs(t *testing.T) {
	security.InitCredentialKey("test-secret")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Listener{}, &models.ListenerUser{}, &models.ProxyUser{}, &models.AccessToken{}, &models.RemoteServer{}, &models.RemoteNodeMirror{}, &models.ProxyUserRemoteNode{}); err != nil {
		t.Fatal(err)
	}
	must := func(v interface{}) {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	pu := models.ProxyUser{Username: "alice", UUID: "11111111-1111-1111-1111-111111111111", SubToken: "test-proactive", Enabled: true}
	must(&pu)
	server := models.RemoteServer{Name: "remote", BaseURL: "http://remote.example.com", Enabled: true}
	must(&server)
	a := "trojan://alice@remote.example.com:443?security=tls&sni=remote.example.com#alice"
	b := "trojan://bob@remote.example.com:443?security=tls&sni=remote.example.com#bob"
	extra, _ := json.Marshal([]string{a, b})
	m := models.RemoteNodeMirror{RemoteServerID: server.ID, RemoteNodeID: 1, Name: "remote", Protocol: "trojan", Enabled: true, ShareURI: a, ShareURIsJSON: string(extra)}
	must(&m)
	must(&models.ProxyUserRemoteNode{ProxyUserID: pu.ID, RemoteNodeMirrorID: m.ID})
	gen := func(l models.Listener, host string, creds []user.Credential) ([]string, error) { return nil, nil }
	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/sub/test?target=shadowrocket", nil)
	raw, err := GenerateUserShadowrocketSubscription(db, pu, req, gen)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(dec)), "\n")
	t.Logf("lines=%d\n%s", len(lines), dec)
	if !strings.Contains(string(dec), "trojan://bob@") {
		t.Error("additional remote share URI missing")
	}
}
