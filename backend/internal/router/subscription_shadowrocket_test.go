package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
	"gopkg.in/yaml.v3"
)

func TestShadowrocketSubscriptionRoutesAndUserAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("PUBLIC_URL", "https://subs.example")
	dir := t.TempDir()

	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Server.SubPath = "/members/sub/"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-shadowrocket-sub"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}

	listener := models.Listener{
		Name: "sr-vless-node", Protocol: "vless", BindAddress: "0.0.0.0", Port: "10443",
		Enabled: true, PublicHost: "node.example.com",
		Config: "{\"users\":[{\"username\":\"sruser\",\"uuid\":\"11111111-1111-1111-1111-111111111111\",\"flow\":\"xtls-rprx-vision\"}]}",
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

	assertShadowrocketYAML := func(w *httptest.ResponseRecorder, label string) map[string]interface{} {
		t.Helper()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", label, w.Code, w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/yaml") {
			t.Fatalf("%s: Content-Type = %q, want text/yaml", label, ct)
		}
		if w.Header().Get("Subscription-Userinfo") == "" {
			t.Fatalf("%s: missing Subscription-Userinfo header", label)
		}
		var doc map[string]interface{}
		if err := yaml.Unmarshal(w.Body.Bytes(), &doc); err != nil {
			t.Fatalf("%s: body is not valid YAML: %v\n%s", label, err, w.Body.String())
		}
		if _, ok := doc["proxies"].([]interface{}); !ok {
			t.Fatalf("%s: missing proxies list:\n%s", label, w.Body.String())
		}
		if _, hasRules := doc["rules"]; hasRules {
			t.Fatalf("%s: shadowrocket YAML must be proxies-only (no rules):\n%s", label, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "11111111-1111-1111-1111-111111111111") {
			t.Fatalf("%s: missing vless UUID:\n%s", label, w.Body.String())
		}
		return doc
	}

	assertShadowrocketYAML(
		get("/api/v1/client/sub/"+pu.SubToken, "Shadowrocket/2.2.93 CFNetwork/1568.100.1 Darwin/24.0.0"),
		"Shadowrocket UA",
	)
	if w := get("/api/v1/client/sub/"+pu.SubToken, "curl/8.0"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "proxy-groups:") {
		t.Fatalf("curl UA should still get full Mihomo YAML, got status=%d body=%.160s", w.Code, w.Body.String())
	}

	for _, p := range []string{
		"/api/v1/client/sub/" + pu.SubToken + "?target=shadowrocket",
		"/sub/" + pu.SubToken + "?target=shadowrocket",
		"/shadowrocket/" + pu.SubToken,
		"/shadowrocket/" + pu.SubToken + "/",
		"/api/v1/client/shadowrocket/" + pu.SubToken,
	} {
		assertShadowrocketYAML(get(p, "curl/8.0"), p)
	}

	for _, tc := range []struct{ path, ua string }{
		{"/members/sub/" + pu.SubToken + "?encrypt=0", "Shadowrocket/2.2.93"},
		{"/sub/" + pu.SubToken + "?target=shadowrocket&encrypt=false", "Mozilla/5.0"},
		{"/shadowrocket/" + pu.SubToken + "?target=clash", "Clash"},
		{"/api/v1/client/shadowrocket/" + pu.SubToken, "Mozilla/5.0"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("User-Agent", tc.ua)
		req.Header.Set("Accept", "text/html, */*")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assertShadowrocketYAML(w, tc.path)
		if got := w.Header().Get("Profile-Web-Page-Url"); got != "https://subs.example/members/sub/"+pu.SubToken+"?html=1" {
			t.Fatalf("profile page URL = %q", got)
		}
	}
	if w := get("/sub/"+pu.SubToken+"?target=clash", "Shadowrocket"); !strings.Contains(w.Body.String(), "proxy-groups:") {
		t.Fatal("explicit Clash target must override Shadowrocket auto-detection")
	}

	accW := get("/api/v1/client/sub/"+access.Token+"?target=shadowrocket", "curl/8.0")
	if accW.Code != http.StatusOK || !strings.HasPrefix(accW.Header().Get("Content-Type"), "text/yaml") || !strings.Contains(accW.Body.String(), "proxies:") {
		t.Fatalf("access token target=shadowrocket: status=%d ct=%q body=%s", accW.Code, accW.Header().Get("Content-Type"), accW.Body.String())
	}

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
	srURL := "https://subs.example/members/sub/" + pu.SubToken + "?target=shadowrocket"
	if info.Links["shadowrocket"] != srURL {
		t.Fatalf("info links.shadowrocket = %q", info.Links["shadowrocket"])
	}

	htmlW := get("/api/v1/client/sub/"+pu.SubToken+"?html=1", "Shadowrocket")
	if htmlW.Code != http.StatusOK {
		t.Fatalf("html page status = %d", htmlW.Code)
	}
	for _, want := range []string{"shadowrocket://add/" + url.QueryEscape(srURL), "id=\"copyShadowrocket\" data-link=\"" + srURL + "\""} {
		if !strings.Contains(htmlW.Body.String(), want) {
			t.Fatalf("html subpage missing %q", want)
		}
	}
}

// TestShadowrocketSubscriptionIncludesShadowQUICOnlyUser checks that a user
// bound only to a ShadowQUIC listener gets that node from ?target=shadowrocket
// in the same Mihomo field form as ?target=clash, and that the HTML page offers
// the Shadowrocket actions. Evidence: real-device Shadowrocket test, 2027-01-01.
func TestShadowrocketSubscriptionIncludesShadowQUICOnlyUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()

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
		Config: "{\"users\":[{\"username\":\"squser\",\"password\":\"sqpass123\"}]}",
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
	if w.Code != http.StatusOK {
		t.Fatalf("ShadowQUIC-only user: expected 200 for Shadowrocket, got %d body=%s", w.Code, w.Body.String())
	}
	var srDoc, clashDoc map[string]interface{}
	if err := yaml.Unmarshal(w.Body.Bytes(), &srDoc); err != nil {
		t.Fatalf("shadowrocket yaml: %v\n%s", err, w.Body.String())
	}
	srProxies, _ := srDoc["proxies"].([]interface{})
	if len(srProxies) != 1 {
		t.Fatalf("expected 1 Shadowrocket proxy, got %d:\n%s", len(srProxies), w.Body.String())
	}
	srSQ, _ := srProxies[0].(map[string]interface{})
	if srSQ["type"] != "shadowquic" || srSQ["username"] != "squser" {
		t.Fatalf("unexpected ShadowQUIC proxy: %#v", srSQ)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/client/sub/"+pu.SubToken+"?target=clash", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("clash target: got %d body=%s", w.Code, w.Body.String())
	}
	if err := yaml.Unmarshal(w.Body.Bytes(), &clashDoc); err != nil {
		t.Fatalf("clash yaml: %v", err)
	}
	clashProxies, _ := clashDoc["proxies"].([]interface{})
	if len(clashProxies) != 1 {
		t.Fatalf("expected 1 clash proxy, got %d", len(clashProxies))
	}
	clashSQ, _ := clashProxies[0].(map[string]interface{})
	if !reflect.DeepEqual(srSQ, clashSQ) {
		t.Fatalf("Shadowrocket ShadowQUIC block differs from clash:\nshadowrocket=%#v\nclash=%#v", srSQ, clashSQ)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/sub/"+pu.SubToken, nil)
	req.Header.Set("Accept", "text/html")
	r.ServeHTTP(w, req)
	page := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(page, "clash://") ||
		!strings.Contains(page, "shadowrocket://add/") {
		t.Fatal("browser page must offer Shadowrocket actions for a ShadowQUIC-only user")
	}
}

func TestShadowrocketSubscriptionIncludesNaiveSudokuTrustTunnel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()

	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-shadowrocket-nst"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}

	security.InitCredentialKey("test-shadowrocket-nst-credential-key")
	encPass, err := security.Encrypt("pass-123")
	if err != nil {
		t.Fatalf("encrypt password: %v", err)
	}
	naiveL := models.Listener{
		Name: "naive-in", Protocol: "naive", BindAddress: "0.0.0.0", Port: "10446",
		Enabled: true, PublicHost: "naive.example.com",
		Config: "{\"network\":[\"tcp\"],\"users\":{\"nuser\":\"pass-123\"}}",
	}
	sudokuL := models.Listener{
		Name: "sudoku-in", Protocol: "sudoku", BindAddress: "0.0.0.0", Port: "10447",
		Enabled: true, PublicHost: "sudoku.example.com",
		Config: "{\"key\":\"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\",\"aead-method\":\"chacha20-poly1305\"}",
	}
	ttL := models.Listener{
		Name: "tt-in", Protocol: "trusttunnel", BindAddress: "0.0.0.0", Port: "10448",
		Enabled: true, PublicHost: "tt.example.com",
		Config: "{\"users\":[{\"username\":\"nuser\",\"password\":\"pass-123\"}]}",
	}
	for _, l := range []*models.Listener{&naiveL, &sudokuL, &ttL} {
		if err := db.Create(l).Error; err != nil {
			t.Fatalf("create listener %s: %v", l.Name, err)
		}
	}

	pu := models.ProxyUser{
		Username: "nuser", UUID: "44444444-4444-4444-4444-444444444444",
		SubToken: "nst-user-token", PasswordEncrypted: encPass, Enabled: true,
	}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	for _, l := range []models.Listener{naiveL, sudokuL, ttL} {
		if err := db.Create(&models.ListenerUser{ListenerID: l.ID, ProxyUserID: pu.ID}).Error; err != nil {
			t.Fatalf("bind %s: %v", l.Name, err)
		}
	}

	r := router.SetupRouterWithDeps(router.Deps{
		DB:      db,
		Config:  cfg,
		Mihomo:  mihomo.NewService(cfg),
		System:  system.NewService(),
		Traffic: traffic.NewService(),
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/client/sub/"+pu.SubToken+"?target=shadowrocket", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for naive+sudoku+trusttunnel user, got %d body=%s", w.Code, w.Body.String())
	}
	var doc struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal yaml: %v\n%s", err, w.Body.String())
	}
	types := map[string]bool{}
	for _, p := range doc.Proxies {
		if typ, ok := p["type"].(string); ok {
			types[typ] = true
		}
	}
	for _, want := range []string{"naive", "sudoku", "trusttunnel"} {
		if !types[want] {
			t.Fatalf("missing %s in shadowrocket YAML:\n%s", want, w.Body.String())
		}
	}

	hw := httptest.NewRecorder()
	hreq := httptest.NewRequest(http.MethodGet, "/sub/"+pu.SubToken, nil)
	hreq.Header.Set("Accept", "text/html")
	r.ServeHTTP(hw, hreq)
	if hw.Code != http.StatusOK || !strings.Contains(hw.Body.String(), "shadowrocket://add/") {
		t.Fatalf("expected Shadowrocket import button on HTML page for Naive/Sudoku/TrustTunnel user")
	}
}
