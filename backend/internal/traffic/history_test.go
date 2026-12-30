package traffic

import (
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newHistoryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := t.Name()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.ProxyUser{}, &models.TrafficRecord{}, &models.PanelSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestTrafficRecordHasHistoryIndexes(t *testing.T) {
	db := newHistoryTestDB(t)
	if !db.Migrator().HasIndex(&models.TrafficRecord{}, "idx_traffic_records_user_created") {
		t.Fatal("missing composite index (proxy_user_id, created_at)")
	}
	if !db.Migrator().HasIndex(&models.TrafficRecord{}, "idx_traffic_records_created") {
		t.Fatal("missing created_at index for retention cleanup")
	}
}

func TestParseHistoryParams(t *testing.T) {
	cases := []struct {
		rng, iv       string
		wantRange     time.Duration
		wantInterval  time.Duration
		wantErrString string
	}{
		{"", "", 24 * time.Hour, 15 * time.Minute, ""},
		{"1h", "auto", time.Hour, time.Minute, ""},
		{"6h", "", 6 * time.Hour, 5 * time.Minute, ""},
		{"7d", "auto", 7 * 24 * time.Hour, 2 * time.Hour, ""},
		{"30d", "auto", 30 * 24 * time.Hour, 6 * time.Hour, ""},
		{"90d", "auto", 90 * 24 * time.Hour, 24 * time.Hour, ""},
		{"24h", "1h", 24 * time.Hour, time.Hour, ""},
		{"7d", "12h", 7 * 24 * time.Hour, 12 * time.Hour, ""},
		{"1d", "", 0, 0, "unsupported range"},
		{"24h", "2w", 0, 0, "interval unit"},
		{"24h", "abc", 0, 0, "interval must look like"},
		{"30d", "1m", 0, 0, "too small for range"},
	}
	for _, c := range cases {
		rd, iv, err := ParseHistoryParams(c.rng, c.iv)
		if c.wantErrString != "" {
			if err == nil || !contains(err.Error(), c.wantErrString) {
				t.Errorf("ParseHistoryParams(%q,%q): want error containing %q, got %v", c.rng, c.iv, c.wantErrString, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseHistoryParams(%q,%q): unexpected error %v", c.rng, c.iv, err)
			continue
		}
		if rd != c.wantRange || iv != c.wantInterval {
			t.Errorf("ParseHistoryParams(%q,%q) = (%v,%v), want (%v,%v)", c.rng, c.iv, rd, iv, c.wantRange, c.wantInterval)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestQueryHistoryAggregatesBuckets(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "hist", UUID: "hist-uuid", SubToken: "hist-token", Enabled: true}
	other := models.ProxyUser{Username: "other", UUID: "other-uuid", SubToken: "other-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 12, 0, 30, 0, time.UTC)
	records := []models.TrafficRecord{
		{ProxyUserID: user.ID, UploadBytes: 1000, DownloadBytes: 2000, CreatedAt: now.Add(-50 * time.Minute)},
		{ProxyUserID: user.ID, UploadBytes: 500, DownloadBytes: 100, CreatedAt: now.Add(-49 * time.Minute)},
		{ProxyUserID: user.ID, UploadBytes: 7000, DownloadBytes: 8000, CreatedAt: now.Add(-10 * time.Minute)},
		{ProxyUserID: other.ID, UploadBytes: 999999, DownloadBytes: 999999, CreatedAt: now.Add(-50 * time.Minute)},
	}
	for i := range records {
		if err := db.Create(&records[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Soft-deleted rows must be ignored by history queries.
	deleted := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 4444, DownloadBytes: 4444, CreatedAt: now.Add(-20 * time.Minute)}
	if err := db.Create(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}

	resp, err := QueryHistory(db, user.ID, HistoryParams{Range: "1h", Interval: "5m", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if resp.IntervalSeconds != 300 {
		t.Fatalf("interval = %d, want 300", resp.IntervalSeconds)
	}
	if resp.TotalUploadBytes != 8500 || resp.TotalDownloadBytes != 10100 {
		t.Fatalf("totals = %d/%d, want 8500/10100", resp.TotalUploadBytes, resp.TotalDownloadBytes)
	}
	if len(resp.Points) < 12 || len(resp.Points) > 14 {
		t.Fatalf("points = %d, expected about 13", len(resp.Points))
	}
	var sawZero, sawFirst, sawSecond bool
	for _, p := range resp.Points {
		if p.Time.Unix()%300 != 0 {
			t.Fatalf("bucket time %v is not aligned to 5m", p.Time)
		}
		if p.UploadBytes == 0 && p.DownloadBytes == 0 {
			sawZero = true
		}
		if p.Time.Equal(time.Date(2026, 12, 15, 11, 10, 0, 0, time.UTC)) {
			if p.UploadBytes != 1500 || p.DownloadBytes != 2100 {
				t.Errorf("first bucket = %d/%d, want 1500/2100", p.UploadBytes, p.DownloadBytes)
			}
			sawFirst = true
		}
		if p.Time.Equal(time.Date(2026, 12, 15, 11, 50, 0, 0, time.UTC)) {
			if p.UploadBytes != 7000 || p.DownloadBytes != 8000 {
				t.Errorf("second bucket = %d/%d, want 7000/8000", p.UploadBytes, p.DownloadBytes)
			}
			sawSecond = true
		}
	}
	if !sawZero || !sawFirst || !sawSecond {
		t.Fatalf("expected zero-filled timeline and populated buckets (zero=%v first=%v second=%v)", sawZero, sawFirst, sawSecond)
	}
}

func TestQueryHistoryRejectsInvalidParams(t *testing.T) {
	db := newHistoryTestDB(t)
	u := models.ProxyUser{Username: "bad", UUID: "bad-uuid", SubToken: "bad-token", Enabled: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := QueryHistory(db, u.ID, HistoryParams{Range: "nope"}); err == nil {
		t.Fatal("expected error for unsupported range")
	}
	if _, err := QueryHistory(db, 0, HistoryParams{}); err == nil {
		t.Fatal("expected error for empty user")
	}
}

func TestCleanupHistoryPreservesCounters(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "clean", UUID: "clean-uuid", SubToken: "clean-token", Enabled: true,
		TrafficUsed: 999, UploadBytes: 500, DownloadBytes: 499}
	other := models.ProxyUser{Username: "keep", UUID: "keep-uuid", SubToken: "keep-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 10, DownloadBytes: 10, CreatedAt: now.Add(-10 * 24 * time.Hour)}
	recent := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 20, DownloadBytes: 20, CreatedAt: now.Add(-time.Hour)}
	otherRecent := models.TrafficRecord{ProxyUserID: other.ID, UploadBytes: 30, DownloadBytes: 30, CreatedAt: now.Add(-time.Hour)}
	for _, r := range []*models.TrafficRecord{&old, &recent, &otherRecent} {
		if err := db.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Soft-delete a row and ensure cleanup physically removes it too.
	soft := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 1, DownloadBytes: 1, CreatedAt: now.Add(-11 * 24 * time.Hour)}
	if err := db.Create(&soft).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&soft).Error; err != nil {
		t.Fatal(err)
	}

	uid := user.ID
	cutoff := now.Add(-7 * 24 * time.Hour)
	deleted, err := CleanupHistory(db, CleanupFilter{UserID: &uid, Before: &cutoff})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("user cleanup deleted %d, want 2 (old + soft-deleted old)", deleted)
	}
	var remaining int64
	if err := db.Unscoped().Model(&models.TrafficRecord{}).Count(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if remaining != 2 {
		t.Fatalf("remaining rows = %d, want 2 (recent rows for both users)", remaining)
	}

	// Global cleanup removes everything, including the other user's rows.
	total, err := CleanupHistory(db, CleanupFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Fatalf("global cleanup deleted %d, want 2", total)
	}
	if err := db.Unscoped().Model(&models.TrafficRecord{}).Count(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("remaining rows after global cleanup = %d, want 0", remaining)
	}

	var got models.ProxyUser
	if err := db.First(&got, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TrafficUsed != 999 || got.UploadBytes != 500 || got.DownloadBytes != 499 {
		t.Fatalf("cleanup mutated usage counters: used=%d up=%d down=%d", got.TrafficUsed, got.UploadBytes, got.DownloadBytes)
	}
	resp, err := QueryHistory(db, user.ID, HistoryParams{Range: "30d", Interval: "1d", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalUploadBytes != 0 || resp.TotalDownloadBytes != 0 {
		t.Fatalf("history after cleanup = %d/%d, want 0/0", resp.TotalUploadBytes, resp.TotalDownloadBytes)
	}
}

func TestMaybeCleanupHistoryRetention(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "ret", UUID: "ret-uuid", SubToken: "ret-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 1, DownloadBytes: 1, CreatedAt: now.Add(-40 * 24 * time.Hour)}
	recent := models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 2, DownloadBytes: 2, CreatedAt: now.Add(-time.Hour)}
	for _, r := range []*models.TrafficRecord{&old, &recent} {
		if err := db.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	// No setting → default 30-day retention removes the 40-day-old row.
	if n, err := MaybeCleanupHistory(db); err != nil || n != 1 {
		t.Fatalf("default retention cleanup: n=%d err=%v", n, err)
	}
	// Re-seed the old row for the explicit-disable check below.
	old = models.TrafficRecord{ProxyUserID: user.ID, UploadBytes: 1, DownloadBytes: 1, CreatedAt: now.Add(-40 * 24 * time.Hour)}
	if err := db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.PanelSetting{Key: RetentionSettingKey, Value: "0"}).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := MaybeCleanupHistory(db); err != nil || n != 0 {
		t.Fatalf("retention 0 should disable cleanup: n=%d err=%v", n, err)
	}
	if err := db.Model(&models.PanelSetting{}).Where("key = ?", RetentionSettingKey).Update("value", "7").Error; err != nil {
		t.Fatal(err)
	}
	if got := RetentionDays(db); got != 7 {
		t.Fatalf("RetentionDays = %d, want 7", got)
	}
	deleted, err := MaybeCleanupHistory(db)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("retention cleanup deleted %d, want 1", deleted)
	}
	var remaining int64
	if err := db.Unscoped().Model(&models.TrafficRecord{}).Count(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("remaining = %d, want 1 recent row", remaining)
	}
	// Invalid / capped setting parsing.
	if err := db.Model(&models.PanelSetting{}).Where("key = ?", RetentionSettingKey).Update("value", "abc").Error; err != nil {
		t.Fatal(err)
	}
	if got := RetentionDays(db); got != DefaultRetentionDays {
		t.Fatalf("invalid retention = %d, want %d", got, DefaultRetentionDays)
	}
	if err := db.Model(&models.PanelSetting{}).Where("key = ?", RetentionSettingKey).Update("value", "99999").Error; err != nil {
		t.Fatal(err)
	}
	if got := RetentionDays(db); got != 3650 {
		t.Fatalf("capped retention = %d, want 3650", got)
	}
}

func TestComputeUserRates(t *testing.T) {
	rates := computeUserRates(
		[]uint{1, 2},
		map[uint]userDelta{1: {up: 1000, down: 2500}, 3: {up: 500, down: 0}},
		5*time.Second,
	)
	if rates[1].UploadRate != 200 || rates[1].DownloadRate != 500 {
		t.Fatalf("user 1 rate = %+v, want 200/500", rates[1])
	}
	if r, ok := rates[2]; !ok || r.UploadRate != 0 || r.DownloadRate != 0 {
		t.Fatalf("idle active user 2 rate = %+v (present=%v), want 0/0", r, ok)
	}
	if rates[3].UploadRate != 100 || rates[3].DownloadRate != 0 {
		t.Fatalf("delta-only user 3 rate = %+v, want 100/0", rates[3])
	}
	if z := computeUserRates(nil, nil, 0); len(z) != 0 {
		t.Fatalf("empty rates = %v", z)
	}
}

func TestCollectorUserRatesStaleness(t *testing.T) {
	c := &Collector{
		lastUserRates: map[uint]UserRate{7: {UploadRate: 10, DownloadRate: 20}},
		userRatesAt:   time.Now(),
	}
	got := c.UserRates()
	if got[7].UploadRate != 10 || got[7].DownloadRate != 20 {
		t.Fatalf("fresh rates = %+v", got)
	}
	got[7] = UserRate{}
	if c.UserRates()[7].UploadRate != 10 {
		t.Fatal("UserRates must return a copy")
	}
	c.userRatesAt = time.Now().Add(-UserRateStaleAfter - time.Second)
	if c.UserRates() != nil {
		t.Fatal("stale rates must return nil")
	}
	var nilCollector *Collector
	if nilCollector.UserRates() != nil {
		t.Fatal("nil collector must return nil")
	}
}

// TestHistorySupportsGoTimeStringCreatedAt guards the modernc SQLite driver
// layout: it stores time.Time via Go's time.String() ("... +0800 CST m=+..."),
// which SQLite date functions cannot parse without normalization.
func TestHistorySupportsGoTimeStringCreatedAt(t *testing.T) {
	db := newHistoryTestDB(t)
	user := models.ProxyUser{Username: "goformat", UUID: "goformat-uuid", SubToken: "goformat-token", Enabled: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	loc := time.FixedZone("CST", 8*3600)
	rawCreated := "2026-12-15 01:08:48.762360041 +0800 CST m=+0.001983811"
	if err := db.Exec(`INSERT INTO traffic_records (proxy_user_id, created_at, upload_bytes, download_bytes, online, deleted_at)
		VALUES (?, ?, 123, 456, 0, NULL)`, user.ID, rawCreated).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 1, 10, 0, 0, loc)
	resp, err := QueryHistory(db, user.ID, HistoryParams{Range: "1h", Interval: "1m", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalUploadBytes != 123 || resp.TotalDownloadBytes != 456 {
		t.Fatalf("totals for Go time.String() row = %d/%d, want 123/456", resp.TotalUploadBytes, resp.TotalDownloadBytes)
	}
	wantBucket := time.Date(2026, 12, 15, 1, 8, 0, 0, loc).UTC()
	var found bool
	for _, p := range resp.Points {
		if p.Time.Equal(wantBucket) {
			found = true
			if p.UploadBytes != 123 || p.DownloadBytes != 456 {
				t.Fatalf("bucket = %d/%d, want 123/456", p.UploadBytes, p.DownloadBytes)
			}
		}
	}
	if !found {
		t.Fatalf("bucket at %s not found in %d points", wantBucket, len(resp.Points))
	}
	cutoff := time.Date(2026, 12, 15, 1, 9, 0, 0, loc)
	deleted, err := CleanupHistory(db, CleanupFilter{UserID: &user.ID, Before: &cutoff})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("cleanup deleted %d Go-format rows, want 1", deleted)
	}
}
