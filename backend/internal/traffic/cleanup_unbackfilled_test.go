package traffic

import (
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestCleanupHistoryKeepsUnbackfilledRecentRows(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "unix0", UUID: "unix0-uuid", SubToken: "unix0-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	recent := time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05-07:00")
	old := time.Now().UTC().Add(-48 * time.Hour).Format("2006-01-02 15:04:05-07:00")
	if err := db.Exec(`INSERT INTO traffic_records (proxy_user_id, created_at, created_at_unix, upload_bytes, download_bytes) VALUES (?, ?, 0, 1, 1)`, user.ID, recent).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO traffic_records (proxy_user_id, created_at, created_at_unix, upload_bytes, download_bytes) VALUES (?, ?, 0, 2, 2)`, user.ID, old).Error; err != nil {
		t.Fatal(err)
	}
	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	deleted, err := CleanupHistory(db, CleanupFilter{Before: &cutoff})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("deleted %d rows, want only the old un-backfilled row", deleted)
	}
	var left int64
	if err := db.Model(&models.TrafficRecord{}).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("remaining rows = %d, want the recent un-backfilled row", left)
	}
}

func TestQueryHistoryUsesUnixRangeIndexWithoutAnalyze(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "plan", UUID: "plan-uuid", SubToken: "plan-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i := 0; i < 300; i++ {
		rec := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 1, DownloadBytes: 1, CreatedAt: now.Add(-time.Duration(i) * time.Minute)}
		if err := db.Create(&rec).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.Raw("EXPLAIN QUERY PLAN "+historyQuerySQL(), historyQueryArgs(user.ID, now.Add(-time.Hour), now, 60)...).Rows()
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	plan := ""
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan += detail + "\n"
	}
	if !strings.Contains(plan, "idx_traffic_records_user_unix") || !strings.Contains(plan, "created_at_unix>?") {
		t.Fatalf("history query did not range-seek created_at_unix without ANALYZE:\n%s", plan)
	}
}

func TestQueryHistoryIncludesUnbackfilledRows(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "legacy", UUID: "legacy-uuid", SubToken: "legacy-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UTC().Add(-10 * time.Minute).Format("2006-01-02 15:04:05-07:00")
	if err := db.Exec(`INSERT INTO traffic_records (proxy_user_id, created_at, created_at_unix, upload_bytes, download_bytes) VALUES (?, ?, 0, 7, 9)`, user.ID, stamp).Error; err != nil {
		t.Fatal(err)
	}
	got, err := QueryHistory(db, user.ID, HistoryParams{Range: "1h", Now: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalUploadBytes != 7 || got.TotalDownloadBytes != 9 {
		t.Fatalf("legacy row totals = %d/%d, want 7/9", got.TotalUploadBytes, got.TotalDownloadBytes)
	}
}
