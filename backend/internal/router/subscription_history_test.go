package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
)

func TestSubscriptionTokenTrafficHistoryAPI(t *testing.T) {
	dir := "/tmp/3m-ui-sub-history-test"
	_ = os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-sub-history"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	pu := models.ProxyUser{Username: "subhist", UUID: "subhist-uuid", SubToken: "subhist-token", Enabled: true}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatal(err)
	}
	disabled := models.ProxyUser{Username: "suboff", UUID: "suboff-uuid", SubToken: "suboff-token", Enabled: true}
	if err := db.Create(&disabled).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&disabled).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := db.Create(&models.TrafficRecord{ProxyUserID: pu.ID, UploadBytes: 111, DownloadBytes: 222, CreatedAt: now.Add(-5 * time.Minute)}).Error; err != nil {
		t.Fatal(err)
	}

	r := router.SetupRouterWithDeps(router.Deps{
		DB:      db,
		Config:  cfg,
		Mihomo:  mihomo.NewService(cfg),
		System:  system.NewService(),
		Traffic: traffic.NewService(),
	})

	type historyPayload struct {
		UserID           uint  `json:"user_id"`
		IntervalSeconds  int64 `json:"interval_seconds"`
		TotalUploadBytes int64 `json:"total_upload_bytes"`
		TotalDownBytes   int64 `json:"total_download_bytes"`
		Points           []struct {
			UploadBytes   int64 `json:"upload_bytes"`
			DownloadBytes int64 `json:"download_bytes"`
		} `json:"points"`
	}

	// Public token-authenticated endpoint.
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/client/sub/"+pu.SubToken+"/traffic/history?range=1h&interval=1h", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("subscription history: status=%d body=%s", w.Code, w.Body.String())
	}
	var body historyPayload
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != pu.ID || body.IntervalSeconds != 3600 || body.TotalUploadBytes != 111 || body.TotalDownBytes != 222 {
		t.Fatalf("subscription history payload = %+v", body)
	}
	if len(body.Points) != 2 {
		t.Fatalf("points = %d, want 2 (1h range / 1h interval + 1)", len(body.Points))
	}

	// Legacy root path works too.
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/client/sub/"+pu.SubToken+"/traffic/history?range=1h", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("legacy subscription history: status=%d body=%s", w.Code, w.Body.String())
	}

	// Invalid token → 404.
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/v1/client/sub/nope/traffic/history", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown token: status=%d body=%s", w.Code, w.Body.String())
	}
	// Disabled user → 403.
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/v1/client/sub/"+disabled.SubToken+"/traffic/history", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("disabled user: status=%d body=%s", w.Code, w.Body.String())
	}
	// Invalid range → 400.
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/v1/client/sub/"+pu.SubToken+"/traffic/history?range=bad", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid range: status=%d body=%s", w.Code, w.Body.String())
	}
	// Panel history endpoint still requires authentication.
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/v1/traffic/history?user_id=1", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("panel history without auth: status=%d, want 401", w.Code)
	}
}
