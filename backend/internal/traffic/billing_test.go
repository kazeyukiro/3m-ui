package traffic

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

func checkBilled(t *testing.T, db *gorm.DB, uid uint, wantUp, wantDown int64, estimated bool) {
	t.Helper()
	g := gin.New()
	g.GET("/users/:id/traffic", user.NewHandler(user.NewService(db)).ListNodeTraffic)
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("/users/%d/traffic", uid), nil))
	var payload struct {
		Items []struct {
			Up        int64 `json:"billed_upload"`
			Down      int64 `json:"billed_download"`
			Used      int64 `json:"billed_used"`
			Estimated bool  `json:"billed_estimated"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || w.Code != 200 || len(payload.Items) != 1 {
		t.Fatalf("unexpected response %s", w.Body)
	}
	got := payload.Items[0]
	if got.Up != wantUp || got.Down != wantDown || got.Used != wantUp+wantDown || got.Estimated != estimated {
		t.Fatalf("got %+v, expected up=%d down=%d estimated=%t", got, wantUp, wantDown, estimated)
	}
}

func TestCollectorPreservesEachSamplesMultiplier(t *testing.T) {
	db := newResetTestDB(t)
	u, l := seedCollectorFixture(t, db, 1)
	f := &fakeMihomo{payloads: [][]byte{
		connectionsJSON(t, 0, 0),
		connectionsJSON(t, 100, 200, snapshotConn{ID: "a", Upload: 100, Download: 200, User: "alice"}),
		connectionsJSON(t, 101, 201, snapshotConn{ID: "a", Upload: 101, Download: 201, User: "alice"}),
		connectionsJSON(t, 102, 202, snapshotConn{ID: "a", Upload: 102, Download: 202, User: "alice"}),
	}}
	c := newTestCollector(t, db, f)
	if err := c.SampleOnce(); err != nil {
		t.Fatal(err)
	}
	if err := c.SampleOnce(); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&l).Update("traffic_multiplier", 1.5).Error; err != nil {
		t.Fatal(err)
	}
	// Two one-byte deltas each round to two bytes, even within one flush.
	if err := c.SampleOnce(); err != nil {
		t.Fatal(err)
	}
	if err := c.CollectOnce(); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&l).Update("traffic_multiplier", 2).Error; err != nil {
		t.Fatal(err)
	}
	checkBilled(t, db, u.ID, 104, 204, false)
	if got := loadUser(t, db, u.ID); got.TrafficUsed != 308 {
		t.Fatalf("total=%d", got.TrafficUsed)
	}
	if err := c.userSvc.AddSampleDetailed(u.ID, 20, 40, []NodeDelta{{ListenerID: l.ID, Up: 10, Down: 20, Multiplier: 2}}, true); err != nil {
		t.Fatal(err)
	}
	checkBilled(t, db, u.ID, 124, 244, false)
}

func TestUpgradeEstimatesLegacyNodeUsageOnlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	open := func() *gorm.DB {
		db, err := database.InitDB(path)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	closeDB := func(db *gorm.DB) {
		pool, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
	}
	db := open()
	u, l := seedCollectorFixture(t, db, 1.5)
	// Simulate the prior schema. Actual billed usage differs from any
	// estimate based on the current multiplier and must remain untouched.
	if err := db.Model(&u).Updates(map[string]any{"traffic_used": 321, "upload_bytes": 111, "download_bytes": 210}).Error; err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		"ALTER TABLE proxy_users DROP COLUMN traffic_epoch",
		"ALTER TABLE user_node_traffics DROP COLUMN billed_upload",
		"ALTER TABLE user_node_traffics DROP COLUMN billed_download",
		"ALTER TABLE user_node_traffics DROP COLUMN billed_estimated",
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec("INSERT INTO user_node_traffics(proxy_user_id,listener_id,upload_bytes,download_bytes,traffic_used) VALUES (?,?,?,?,?)", u.ID, l.ID, 100, 200, 300).Error; err != nil {
		t.Fatal(err)
	}
	closeDB(db)
	db = open()
	checkBilled(t, db, u.ID, 150, 300, true)
	if err := db.Model(&l).Update("traffic_multiplier", 2).Error; err != nil {
		t.Fatal(err)
	}
	closeDB(db)
	db = open()
	defer closeDB(db)
	checkBilled(t, db, u.ID, 150, 300, true)
	if err := NewUserService(db).AddSampleDetailed(u.ID, 20, 40, []NodeDelta{{ListenerID: l.ID, Up: 10, Down: 20, Multiplier: 2}}, true); err != nil {
		t.Fatal(err)
	}
	checkBilled(t, db, u.ID, 170, 340, true)
	got := loadUser(t, db, u.ID)
	if got.TrafficUsed != 381 || got.UploadBytes != 131 || got.DownloadBytes != 250 || got.TrafficEpoch != 0 {
		t.Fatalf("upgrade modified exact usage: %d up %d down %d total", got.UploadBytes, got.DownloadBytes, got.TrafficUsed)
	}
	var node models.UserNodeTraffic
	if err := db.Where("proxy_user_id = ? AND listener_id = ?", u.ID, l.ID).First(&node).Error; err != nil {
		t.Fatal(err)
	}
	if node.UploadBytes != 110 || node.DownloadBytes != 220 || node.TrafficUsed != 330 {
		t.Fatalf("upgrade lost raw usage: %+v", node)
	}
	if _, err := user.NewService(db).ResetTraffic(u.ID); err != nil {
		t.Fatal(err)
	}
	if err := NewUserService(db).AddSampleDetailed(u.ID, 20, 40, []NodeDelta{{ListenerID: l.ID, Up: 10, Down: 20, Multiplier: 2}}, true); err != nil {
		t.Fatal(err)
	}
	checkBilled(t, db, u.ID, 20, 40, false)
	if got := loadUser(t, db, u.ID); got.TrafficUsed != 60 || got.TrafficEpoch != 1 {
		t.Fatalf("reset usage=%d cycle=%d", got.TrafficUsed, got.TrafficEpoch)
	}
}
