package router_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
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

	// A browser-like Accept header must not turn client imports into a web page.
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
		assertBase64VLESS(w, tc.path)
		if got := w.Header().Get("Profile-Web-Page-Url"); got != "https://subs.example/members/sub/"+pu.SubToken+"?html=1" {
			t.Fatalf("profile page URL = %q", got)
		}
	}
	if w := get("/sub/"+pu.SubToken+"?target=clash", "Shadowrocket"); !strings.HasPrefix(w.Header().Get("Content-Type"), "text/yaml") {
		t.Fatal("explicit Clash target must override Shadowrocket auto-detection")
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
	srURL := "https://subs.example/members/sub/" + pu.SubToken + "?target=shadowrocket"
	if info.Links["shadowrocket"] != srURL {
		t.Fatalf("info links.shadowrocket = %q", info.Links["shadowrocket"])
	}

	// 5. HTML subscription page includes Shadowrocket one-tap import and copy URL.
	htmlW := get("/api/v1/client/sub/"+pu.SubToken+"?html=1", "Shadowrocket")
	if htmlW.Code != http.StatusOK {
		t.Fatalf("html page status = %d", htmlW.Code)
	}
	for _, want := range []string{"shadowrocket://add/" + url.QueryEscape(srURL), `id="copyShadowrocket" data-link="` + srURL + `"`} {
		if !strings.Contains(htmlW.Body.String(), want) {
			t.Fatalf("html subpage missing %q", want)
		}
	}

	// Exercise the actual node builder and both targets for the same account.
	snell := models.Listener{
		Name: "snell", Protocol: "snell", Port: "41000", Enabled: true, PublicHost: "snell.example",
		Config: `{"psk":"node-key","version":6,"mode":"unshaped"}`,
	}
	if err := db.Create(&snell).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: snell.ID, ProxyUserID: pu.ID}).Error; err != nil {
		t.Fatal(err)
	}
	native := "snell://" + base64.RawStdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:node-key@snell.example:41000"))
	for target, want := range map[string]string{"shadowrocket": native, "v2ray": "snell://snell.example:41000?"} {
		w := get("/sub/"+pu.SubToken+"?target="+target+"&encrypt=0", "Shadowrocket")
		assertBase64VLESS(w, target)
		dec, _ := base64.StdEncoding.DecodeString(w.Body.String())
		if !strings.Contains(string(dec), want) || !strings.Contains(string(dec), "mode=unshaped") {
			t.Fatalf("%s lost the expected Snell format: %s", target, dec)
		}
	}
}

func TestShadowrocketSubscriptionRejectsOnlyUnsupportedProtocols(t *testing.T) {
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

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/sub/"+pu.SubToken, nil)
	req.Header.Set("Accept", "text/html")
	r.ServeHTTP(w, req)
	page := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(page, "clash://") ||
		strings.Contains(page, "shadowrocket://add/") || strings.Contains(page, `id="copyShadowrocket"`) {
		t.Fatal("browser page must omit unusable Shadowrocket actions while keeping Clash import")
	}
}

func TestShadowrocketSubscriptionNaiveListenerHandling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()

	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-shadowrocket-naive"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}

	security.InitCredentialKey("test-shadowrocket-naive-credential-key")
	encPass, err := security.Encrypt("naive-pass-123")
	if err != nil {
		t.Fatalf("encrypt password: %v", err)
	}
	naiveCfg := `{"network":["tcp"],"users":{"nuser":"naive-pass-123"}}`
	naiveL := models.Listener{
		Name: "naive-in", Protocol: "naive", BindAddress: "0.0.0.0", Port: "10446",
		Enabled: true, PublicHost: "naive.example.com", Config: naiveCfg,
	}
	vlessL := models.Listener{
		Name: "vless-in", Protocol: "vless", BindAddress: "0.0.0.0", Port: "10447",
		Enabled: true, PublicHost: "vless.example.com",
		Config: `{"users":[{"username":"mixeduser","uuid":"33333333-3333-3333-3333-333333333333"}]}`,
	}
	for _, l := range []*models.Listener{&naiveL, &vlessL} {
		if err := db.Create(l).Error; err != nil {
			t.Fatalf("create listener: %v", err)
		}
	}

	naiveOnly := models.ProxyUser{
		Username: "nuser", UUID: "44444444-4444-4444-4444-444444444444",
		SubToken: "naive-only-token", PasswordEncrypted: encPass, Enabled: true,
	}
	mixed := models.ProxyUser{
		Username: "mixeduser", UUID: "33333333-3333-3333-3333-333333333333",
		SubToken: "mixed-user-token", PasswordEncrypted: encPass, Enabled: true,
	}
	for _, u := range []*models.ProxyUser{&naiveOnly, &mixed} {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
	}
	// Naive-only user bound solely to the Naive listener.
	if err := db.Create(&models.ListenerUser{ListenerID: naiveL.ID, ProxyUserID: naiveOnly.ID}).Error; err != nil {
		t.Fatalf("bind naive-only: %v", err)
	}
	// Mixed user bound to both VLESS and Naive (credentials for nuser exist on the Naive listener).
	if err := db.Create(&models.ListenerUser{ListenerID: vlessL.ID, ProxyUserID: mixed.ID}).Error; err != nil {
		t.Fatalf("bind mixed vless: %v", err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: naiveL.ID, ProxyUserID: mixed.ID}).Error; err != nil {
		t.Fatalf("bind mixed naive: %v", err)
	}

	naiveAccess := models.AccessToken{
		Name: "naive-access", Token: "naive-access-token", Enabled: true, ListenerID: naiveL.ID,
	}
	if err := db.Create(&naiveAccess).Error; err != nil {
		t.Fatalf("create access token: %v", err)
	}

	r := router.SetupRouterWithDeps(router.Deps{
		DB:      db,
		Config:  cfg,
		Mihomo:  mihomo.NewService(cfg),
		System:  system.NewService(),
		Traffic: traffic.NewService(),
	})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	// 1. Mixed user still gets a valid Base64 list with the VLESS link and no fabricated Naive URI.
	w := get("/api/v1/client/sub/" + mixed.SubToken + "?target=shadowrocket")
	if w.Code != http.StatusOK {
		t.Fatalf("mixed user shadowrocket status = %d body = %s", w.Code, w.Body.String())
	}
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(w.Body.String()))
	if err != nil {
		t.Fatalf("mixed user body is not base64: %v", err)
	}
	if !strings.Contains(string(dec), "vless://") || strings.Contains(string(dec), "naive.example.com") {
		t.Fatalf("mixed user decoded links unexpected:\n%s", dec)
	}

	// 2. Naive-only user receives 422 with actionable guidance, while Mihomo YAML still serves type: naive.
	w = get("/api/v1/client/sub/" + naiveOnly.SubToken + "?target=shadowrocket")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("naive-only shadowrocket status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "target=mihomo") {
		t.Fatalf("naive-only 422 error should mention target=mihomo alternative, body=%s", w.Body.String())
	}
	yw := get("/api/v1/client/sub/" + naiveOnly.SubToken + "?target=mihomo")
	if yw.Code != http.StatusOK || !strings.Contains(yw.Body.String(), "type: naive") {
		t.Fatalf("naive-only mihomo YAML should contain type: naive, status=%d body=%.300s", yw.Code, yw.Body.String())
	}

	// 3. Access token on a Naive listener: shadowrocket target returns 422 with guidance; default YAML works.
	w = get("/api/v1/client/sub/" + naiveAccess.Token + "?target=shadowrocket")
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "target=mihomo") {
		t.Fatalf("naive access token shadowrocket expected 422 with guidance, got %d body=%s", w.Code, w.Body.String())
	}
	aw := get("/api/v1/client/sub/" + naiveAccess.Token + "?target=mihomo")
	if aw.Code != http.StatusOK || !strings.Contains(aw.Body.String(), "type: naive") {
		t.Fatalf("naive access token YAML expected type: naive, status=%d body=%.300s", aw.Code, aw.Body.String())
	}
}
