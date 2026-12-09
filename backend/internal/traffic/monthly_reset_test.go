package traffic

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

func newResetTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := database.InitDB(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func seedUser(t *testing.T, db *gorm.DB, name string) models.ProxyUser {
	t.Helper()
	u := models.ProxyUser{
		Username:      name,
		UUID:          "11111111-2222-3333-4444-555555555555",
		TrafficUsed:   4096,
		UploadBytes:   1024,
		DownloadBytes: 3072,
		TrafficLimit:  1 << 30,
		Enabled:       true,
		SubToken:      "sub-" + name,
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return u
}

func setResetDay(t *testing.T, db *gorm.DB, value string) {
	t.Helper()
	if err := db.Create(&models.PanelSetting{Key: "traffic_reset_day", Value: value}).Error; err != nil {
		t.Fatalf("seed reset day: %v", err)
	}
}

// A reset day of 31 must still fire in a 30-day month (and February) by
// clamping to the last day, instead of silently skipping the month.
func TestMonthlyResetClampsToLastDayOfShortMonth(t *testing.T) {
	db := newResetTestDB(t)
	u := seedUser(t, db, "alice")
	setResetDay(t, db, "31")

	feb28 := time.Date(2026, time.February, 28, 10, 0, 0, 0, time.Local)
	maybeResetMonthlyTrafficAt(db, feb28)

	var got models.ProxyUser
	if err := db.First(&got, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TrafficUsed != 0 || got.UploadBytes != 0 || got.DownloadBytes != 0 {
		t.Fatalf("expected counters reset on Feb 28 with day=31, got %+v", got)
	}
}

// Before the effective reset day nothing happens; after it, a second call in
// the same month must not wipe traffic again.
func TestMonthlyResetIsIdempotentPerMonth(t *testing.T) {
	db := newResetTestDB(t)
	u := seedUser(t, db, "bob")
	setResetDay(t, db, "15")

	early := time.Date(2026, time.March, 14, 23, 59, 0, 0, time.Local)
	maybeResetMonthlyTrafficAt(db, early)

	var before models.ProxyUser
	if err := db.First(&before, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if before.TrafficUsed != 4096 {
		t.Fatalf("reset ran before the configured day: %+v", before)
	}

	due := time.Date(2026, time.March, 15, 0, 5, 0, 0, time.Local)
	maybeResetMonthlyTrafficAt(db, due)

	var after models.ProxyUser
	if err := db.First(&after, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if after.TrafficUsed != 0 {
		t.Fatalf("expected reset on the configured day, got %+v", after)
	}

	// Traffic accrues again; a later tick in the same month must leave it alone.
	if err := db.Model(&models.ProxyUser{}).Where("id = ?", u.ID).
		Updates(map[string]interface{}{"traffic_used": 777}).Error; err != nil {
		t.Fatal(err)
	}
	maybeResetMonthlyTrafficAt(db, time.Date(2026, time.March, 20, 9, 0, 0, 0, time.Local))

	var later models.ProxyUser
	if err := db.First(&later, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if later.TrafficUsed != 777 {
		t.Fatalf("second reset in the same month wiped traffic: %+v", later)
	}
}

// A legacy "2006-01-02" marker for the current month must be honoured, so
// upgrading the panel cannot reset a month that already ran.
func TestMonthlyResetAcceptsLegacyDayMarker(t *testing.T) {
	db := newResetTestDB(t)
	u := seedUser(t, db, "carol")
	setResetDay(t, db, "1")
	if err := db.Create(&models.PanelSetting{Key: "traffic_reset_last", Value: "2026-04-01"}).Error; err != nil {
		t.Fatal(err)
	}

	maybeResetMonthlyTrafficAt(db, time.Date(2026, time.April, 2, 8, 0, 0, 0, time.Local))

	var got models.ProxyUser
	if err := db.First(&got, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TrafficUsed != 4096 {
		t.Fatalf("legacy marker was ignored and traffic was reset twice: %+v", got)
	}
}
