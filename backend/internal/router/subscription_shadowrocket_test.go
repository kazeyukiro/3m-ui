package router_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
)

func TestShadowrocketSubscriptionRoutesAndUserAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := "/tmp/3m-ui-shadowrocket-sub-test"
	_ = os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-shadowrocket-sub"
	_ = os.MkdirAll(dir, 0o755)

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}

	listener := models.Listener{
		Name: "sr-vless-node", Protocol: "vless", BindAddress: "0.0.0.0", Port: "10443",
		Enabled: true, PublicHost: "node.example.com",
		Config: `{"users":[{"username":"sruser","uuid":"11111111-1111-1111-1111-111111111111","flow":"xtls-rprx-vision"}]}`,
	}
	if err := db.Create(&listener).Error; err != nil {
		t.Fatalf("create listener: %v", err)
	}
	pu := models.ProxyUser{
		Username: "sruser", UUID: "11111111-1111-1111-1111-111111111111",
		SubToken: "sr-sub-token-001", Enabled: true,
	}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatalf("create proxy user: %v", err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: listener.ID, ProxyUserID: pu.ID}).Error; err != nil {
		t.Fatalf("bind listener: %v", err)
	}
	access := models.AccessToken{
		Name: "sr-access", Token: "sr-access-token-1", Enabled: true, ListenerID: listener.ID,
	}
	if err := db.Create(&access).Error; err != nil {
		t.Fatalf("create access token: %v", err)
	}

	// The access-token API advertises this exact URL shape; it must not 400.
	srLink := converter.GetSubscriptionURL(cfg, nil, access.Token, "shadowrocket")
	if !strings.HasSuffix(srLink, "?target=shadowrocket") {
		t.Fatalf("unexpected shadowrocket_link from GetSubscriptionURL: %s", srLink)
	}

	r := router.SetupRouterWithDeps(router.Deps{
		DB:      db,
		Config:  cfg,
		Mihomo:  mihomo.NewService(cfg),
		System:  system.NewService(),
		Traffic: traffic.NewService(),
	})

	get := func(path, ua string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		r.ServeHTTP(w, req)
		return w
	}

	assertBase64VLESS := func(w *httptest.ResponseRecorder, label string) {
		t.Helper()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", label, w.Code, w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Fatalf("%s: Content-Type = %q, want text/plain", label, ct)
		}
		if w.Header().Get("Subscription-Userinfo") == "" {
			t.Fatalf("%s: missing Subscription-Userinfo header", label)
		}
		dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(w.Body.String()))
		if err != nil {
			t.Fatalf("%s: body is not standard base64: %v\n%s", label, err, w.Body.String())
		}
		body := string(dec)
		if !strings.Contains(body, "vless://11111111-1111-1111-1111-111111111111@node.example.com:10443") {
			t.Fatalf("%s: decoded body missing vless node:\n%s", label, body)
		}
		if strings.Contains(body, "proxies:") {
			t.Fatalf("%s: body decoded to YAML, want share URIs:\n%s", label, body)
		}
	}

	// 1. Shadowrocket User-Agent auto-detection returns Base64, not Mihomo YAML.
	assertBase64VLESS(
		get("/api/v1/client/sub/"+pu.SubToken, "Shadowrocket/2.2.93 CFNetwork/1568.100.1 Darwin/24.0.0"),
		"Shadowrocket UA",
	)
	// Default UA still gets YAML (regression guard).
	if w := get("/api/v1/client/sub/"+pu.SubToken, "curl/8.0"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "proxies:") {
		t.Fatalf("curl UA should still get YAML, got status=%d body=%.120s", w.Code, w.Body.String())
	}

	// 2. Explicit ?target=shadowrocket, short paths, and trailing slash variants.
	for _, p := range []string{
		"/api/v1/client/sub/" + pu.SubToken + "?target=shadowrocket",
		"/sub/" + pu.SubToken + "?target=shadowrocket",
		"/shadowrocket/" + pu.SubToken,
		"/shadowrocket/" + pu.SubToken + "/",
		"/api/v1/client/shadowrocket/" + pu.SubToken,
	} {
		assertBase64VLESS(get(p, "curl/8.0"), p)
	}

	// 3. AccessToken shadowrocket_link works (previously returned 400).
	accW := get("/api/v1/client/sub/"+access.Token+"?target=shadowrocket", "curl/8.0")
	if accW.Code != http.StatusOK {
		t.Fatalf("access token target=shadowrocket: status=%d body=%s", accW.Code, accW.Body.String())
	}
	if dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(accW.Body.String())); err != nil || !strings.Contains(string(dec), "vless://") {
		t.Fatalf("access token body did not decode to vless URIs: err=%v", err)
	}

	// 4. ?format=info advertises shadowrocket link.
	infoW := get("/api/v1/client/sub/"+pu.SubToken+"?format=info", "curl/8.0")
	if infoW.Code != http.StatusOK {
		t.Fatalf("info status = %d", infoW.Code)
	}
	var info struct {
		Links map[string]string `json:"links"`
	}
	if err := json.Unmarshal(infoW.Body.Bytes(), &info); err != nil {
		t.Fatalf("parse info json: %v", err)
	}
	if !strings.Contains(info.Links["shadowrocket"], "?target=shadowrocket") {
		t.Fatalf("info links.shadowrocket = %q", info.Links["shadowrocket"])
	}

	// 5. HTML subscription page includes Shadowrocket one-tap import and copy URL.
	htmlW := get("/api/v1/client/sub/"+pu.SubToken+"?html=1", "Mozilla/5.0")
	if htmlW.Code != http.StatusOK {
		t.Fatalf("html page status = %d", htmlW.Code)
	}
	for _, want := range []string{"shadowrocket://add/", "id=\"copyShadowrocket\"", "target=shadowrocket"} {
		if !strings.Contains(htmlW.Body.String(), want) {
			t.Fatalf("html subpage missing %q", want)
		}
	}
}

func TestShadowrocketSubscriptionRejectsOnlyUnsupportedProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := "/tmp/3m-ui-shadowrocket-only-unsupported-test"
	_ = os.RemoveAll(dir)
	defer os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)

	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-shadowrocket-only-unsupported"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	listener := models.Listener{
		Name: "sr-sq-node", Protocol: "shadowquic", BindAddress: "0.0.0.0", Port: "10444",
		Enabled: true, PublicHost: "sq.example.com",
		Config: `{"users":[{"username":"squser","password":"sqpass123"}]}`,
	}
	if err := db.Create(&listener).Error; err != nil {
		t.Fatalf("create listener: %v", err)
	}
	pu := models.ProxyUser{
		Username: "squser", UUID: "22222222-2222-2222-2222-222222222222",
		SubToken: "sr-sq-token-001", Enabled: true,
	}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: listener.ID, ProxyUserID: pu.ID}).Error; err != nil {
		t.Fatalf("bind: %v", err)
	}

	r := router.SetupRouterWithDeps(router.Deps{
		DB:      db,
		Config:  cfg,
		Mihomo:  mihomo.NewService(cfg),
		System:  system.NewService(),
		Traffic: traffic.NewService(),
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/client/sub/"+pu.SubToken+"?target=shadowrocket", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ShadowQUIC-only user: expected 422 for Shadowrocket, got %d body=%s", w.Code, w.Body.String())
	}
}
