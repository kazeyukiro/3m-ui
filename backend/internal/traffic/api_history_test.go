package traffic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func ginContext(method, target string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, nil)
	return c, w
}

func TestTrafficUsersIncludeRealTimeRates(t *testing.T) {
	db := newHistoryTestDB(t)
	u := models.ProxyUser{Username: "rated", UUID: "rated-uuid", SubToken: "rated-token", Enabled: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	collector := &Collector{
		lastUserRates: map[uint]UserRate{u.ID: {UploadRate: 1234, DownloadRate: 5678}},
		userRatesAt:   time.Now(),
	}
	h := NewHandler(nil, collector, db)
	c, w := ginContext(http.MethodGet, "/api/v1/traffic/users")
	h.Users(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out []UserTraffic
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].UploadRate != 1234 || out[0].DownloadRate != 5678 {
		t.Fatalf("users payload = %+v", out)
	}
}

func TestTrafficHistoryHandlers(t *testing.T) {
	db := newHistoryTestDB(t)
	u := models.ProxyUser{Username: "apihist", UUID: "apihist-uuid", SubToken: "apihist-token", Enabled: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := db.Create(&models.TrafficRecord{ProxyUserID: u.ID, UploadBytes: 111, DownloadBytes: 222, CreatedAt: now.Add(-5 * time.Minute)}).Error; err != nil {
		t.Fatal(err)
	}
	h := NewHandler(nil, nil, db)

	// Missing user_id → 400.
	c, w := ginContext(http.MethodGet, "/api/v1/traffic/history")
	h.History(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing user_id: status=%d", w.Code)
	}
	// Unknown user → 404.
	c, w = ginContext(http.MethodGet, "/api/v1/traffic/history?user_id=9999")
	h.History(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown user: status=%d", w.Code)
	}
	// Invalid range → 400.
	c, w = ginContext(http.MethodGet, "/api/v1/traffic/history?user_id=1&range=bad")
	h.History(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid range: status=%d", w.Code)
	}
	// Valid query.
	c, w = ginContext(http.MethodGet, "/api/v1/traffic/history?user_id=1&range=1h&interval=5m")
	h.History(c)
	if w.Code != http.StatusOK {
		t.Fatalf("history: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp HistoryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.UserID != u.ID || resp.IntervalSeconds != 300 || resp.TotalUploadBytes != 111 || resp.TotalDownloadBytes != 222 {
		t.Fatalf("history resp = %+v", resp)
	}
	if len(resp.Points) < 12 {
		t.Fatalf("points = %d", len(resp.Points))
	}

	// Per-user cleanup.
	c, w = ginContext(http.MethodDelete, "/api/v1/traffic/history?user_id=1")
	h.DeleteHistory(c)
	if w.Code != http.StatusOK {
		t.Fatalf("delete user history: status=%d body=%s", w.Code, w.Body.String())
	}
	var del struct {
		Deleted int64 `json:"deleted"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &del); err != nil || del.Deleted != 1 {
		t.Fatalf("delete user history payload = %s", w.Body.String())
	}
	// Bad user_id → 400.
	c, w = ginContext(http.MethodDelete, "/api/v1/traffic/history?user_id=abc")
	h.DeleteHistory(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad user_id: status=%d", w.Code)
	}
	// Global cleanup with no rows left.
	c, w = ginContext(http.MethodDelete, "/api/v1/traffic/history")
	h.DeleteHistory(c)
	if w.Code != http.StatusOK {
		t.Fatalf("global cleanup: status=%d", w.Code)
	}
}
