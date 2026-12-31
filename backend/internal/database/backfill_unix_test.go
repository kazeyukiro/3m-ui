package database

import (
	"path/filepath"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestBackfillTrafficRecordUnixLeavesUnparseableRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backfill.db")
	db, err := gorm.Open(sqlite.New(sqlite.Config{DriverName: SQLiteDriverName, DSN: sqliteDSN(path)}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.TrafficRecord{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO traffic_records (proxy_user_id, created_at, created_at_unix, upload_bytes, download_bytes) VALUES (1, 'not-a-date', 0, 1, 1)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := backfillTrafficRecordUnix(db); err != nil {
		t.Fatalf("backfill failed on an unparseable created_at: %v", err)
	}
	var unix int64
	if err := db.Raw(`SELECT created_at_unix FROM traffic_records WHERE created_at = 'not-a-date'`).Scan(&unix).Error; err != nil {
		t.Fatal(err)
	}
	if unix != 0 {
		t.Fatalf("unparseable row unix = %d, want 0", unix)
	}
}
