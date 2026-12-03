package onboard

import (
	"net/http/httptest"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/listener"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type noopApplier struct{}

func (noopApplier) ApplyConfig(string) error { return nil }

func newTestService(t *testing.T, tag string) *Service {
	t.Helper()
	security.InitCredentialKey("test-secret-key-32bytes-long!!!!")
	db, err := gorm.Open(sqlite.Open("file:onboard_"+tag+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Listener{}, &models.ListenerVersion{}, &models.ProxyUser{}, &models.ListenerUser{}); err != nil {
		t.Fatal(err)
	}
	ln := listener.NewService(db, t.TempDir()+"/config.yaml", noopApplier{})
	return NewService(db, ln, user.NewService(db))
}

func TestCreateBuildsListenerUserAndLinks(t *testing.T) {
	svc := newTestService(t, "full")
	req := httptest.NewRequest("POST", "http://203.0.113.10/api/v1/nodes/one-click", nil)

	res, err := svc.Create(Input{Protocol: "vless"}, req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.Listener == nil || res.Listener.ID == 0 {
		t.Fatal("listener not returned")
	}
	if !res.Listener.Enabled {
		t.Fatal("listener should be enabled")
	}
	if res.Listener.Port == "" || res.Listener.Port == "0" {
		t.Fatalf("port not allocated: %q", res.Listener.Port)
	}
	if res.Username == "" || res.Password == "" || res.UUID == "" {
		t.Fatalf("missing account secrets: %#v", res)
	}
	if res.Username != res.Listener.Name {
		t.Fatalf("username %q should follow node name %q", res.Username, res.Listener.Name)
	}
	if res.Subscription == "" || res.Links["clash"] == "" || res.Links["singbox"] == "" {
		t.Fatalf("missing subscription links: %#v", res.Links)
	}
	for _, format := range []string{"mihomo", "clash", "singbox", "v2ray", "loon", "surge", "quanx"} {
		if res.Links[format] == "" {
			t.Fatalf("missing %s link", format)
		}
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("public host should not warn: %v", res.Warnings)
	}

	var binding models.ListenerUser
	if err := svc.db.Where("listener_id = ? AND proxy_user_id = ?", res.Listener.ID, res.User.ID).First(&binding).Error; err != nil {
		t.Fatalf("binding missing: %v", err)
	}
}

func TestCreateAutoNamesAreUnique(t *testing.T) {
	svc := newTestService(t, "unique")
	req := httptest.NewRequest("POST", "http://198.51.100.7/api/v1/nodes/one-click", nil)
	first, err := svc.Create(Input{}, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(Input{}, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Listener.Name == second.Listener.Name {
		t.Fatalf("duplicate node name: %q", first.Listener.Name)
	}
	if first.Username == second.Username {
		t.Fatalf("duplicate username: %q", first.Username)
	}
	if first.Listener.Port == second.Listener.Port {
		t.Fatalf("duplicate port: %q", first.Listener.Port)
	}
}

func TestCreateRenamesTakenNodeName(t *testing.T) {
	svc := newTestService(t, "nameclash")
	req := httptest.NewRequest("POST", "http://198.51.100.7/api/v1/nodes/one-click", nil)
	first, err := svc.Create(Input{Name: "edge"}, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Listener.Name != "edge" {
		t.Fatalf("first name=%q", first.Listener.Name)
	}
	second, err := svc.Create(Input{Name: "edge"}, req)
	if err != nil {
		t.Fatal(err)
	}
	if second.Listener.Name != "edge-2" {
		t.Fatalf("second name=%q want edge-2", second.Listener.Name)
	}
}

func TestCreateKeepsUsernameUnique(t *testing.T) {
	svc := newTestService(t, "username")
	existing, err := svc.users.QuickCreate(user.QuickCreateInput{Username: "my-node"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://198.51.100.7/api/v1/nodes/one-click", nil)
	res, err := svc.Create(Input{Protocol: "vless", Name: "my-node"}, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Username == existing.User.Username {
		t.Fatalf("username collided with existing account %q", existing.User.Username)
	}
}

func TestCreateRejectsUnsupportedProtocol(t *testing.T) {
	svc := newTestService(t, "badproto")
	req := httptest.NewRequest("POST", "http://198.51.100.7/api/v1/nodes/one-click", nil)
	if _, err := svc.Create(Input{Protocol: "wireguard"}, req); err == nil {
		t.Fatal("expected unsupported protocol error")
	}
	var listeners int64
	if err := svc.db.Model(&models.Listener{}).Count(&listeners).Error; err != nil {
		t.Fatal(err)
	}
	if listeners != 0 {
		t.Fatalf("listener left behind after failure: %d", listeners)
	}
	var users int64
	if err := svc.db.Model(&models.ProxyUser{}).Count(&users).Error; err != nil {
		t.Fatal(err)
	}
	if users != 0 {
		t.Fatalf("user left behind after failure: %d", users)
	}
}

func TestSubscriptionHostWarning(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"http://203.0.113.10/sub/abc", ""},
		{"https://node.example.com/sub/abc", ""},
		{"http://127.0.0.1:8080/sub/abc", WarningPublicHostPrivate},
		{"http://localhost/sub/abc", WarningPublicHostPrivate},
		{"http://192.168.1.2:8080/sub/abc", WarningPublicHostPrivate},
		{"http://[::1]:8080/sub/abc", WarningPublicHostPrivate},
	}
	for _, tc := range cases {
		if got := subscriptionHostWarning(tc.url); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.url, got, tc.want)
		}
	}
}
