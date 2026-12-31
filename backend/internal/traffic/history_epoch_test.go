package traffic

import (
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestQueryHistoryDoesNotDoubleCountUnixZeroWhenFromIsEpoch(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "epoch", UUID: "epoch-uuid", SubToken: "epoch-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	stamp := now.Add(-10 * time.Minute).Format("2006-01-02 15:04:05-07:00")
	if err := db.Exec(`INSERT INTO traffic_records (proxy_user_id, created_at, created_at_unix, upload_bytes, download_bytes) VALUES (?, ?, 0, 11, 22)`, user.ID, stamp).Error; err != nil {
		t.Fatal(err)
	}

	type bucketRow struct {
		Bucket int64
		Up     int64
		Down   int64
	}
	var rows []bucketRow
	from := time.Unix(0, 0).UTC()
	if err := db.Raw(historyQuerySQL(), historyQueryArgs(user.ID, from, now, 60)...).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var totalUp, totalDown int64
	for _, r := range rows {
		totalUp += r.Up
		totalDown += r.Down
	}
	if totalUp != 11 || totalDown != 22 {
		t.Fatalf("epoch-from totals = %d/%d, want 11/22 (double-counted unix=0 row)", totalUp, totalDown)
	}
}
