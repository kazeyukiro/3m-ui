package subpull

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "subpull.db")
	db, err := gorm.Open(sqlite.Open(path+"?_busy_timeout=5000"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("raw db: %v", err)
	}
	// Match production: one connection serializes writers.
	sqlDB.SetMaxOpenConns(1)
	if _, err := sqlDB.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatalf("wal: %v", err)
	}
	if err := db.AutoMigrate(&models.ProxyUser{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func newUser(t *testing.T, db *gorm.DB, limit int) *models.ProxyUser {
	t.Helper()
	u := &models.ProxyUser{
		Username:     "u-" + time.Now().Format("150405.000000"),
		UUID:         "11111111-2222-3333-4444-555555555555",
		Enabled:      true,
		SubPullLimit: limit,
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

// Concurrent pulls must stop exactly at the limit. The old read-modify-write
// implementation compared a stale count before writing count+1.
func TestEnforceConcurrentPullsStopAtLimit(t *testing.T) {
	db := newTestDB(t)
	u := newUser(t, db, 5)

	const attempts = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	var ok, limited int
	var otherErrors []error
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := Enforce(db, u.ID, 5)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ErrLimitReached):
				limited++
			default:
				otherErrors = append(otherErrors, err)
			}
		}()
	}
	wg.Wait()

	if len(otherErrors) > 0 {
		t.Fatalf("unexpected errors: %v", otherErrors)
	}
	if ok != 5 {
		t.Fatalf("successful pulls = %d, want exactly 5 (limited=%d)", ok, limited)
	}
	if limited != attempts-5 {
		t.Fatalf("limited pulls = %d, want %d", limited, attempts-5)
	}

	var got models.ProxyUser
	if err := db.First(&got, u.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got.SubPullCount != 5 {
		t.Fatalf("stored count = %d, want 5", got.SubPullCount)
	}
	if got.SubPullWindowStart == nil {
		t.Fatal("window start not recorded")
	}
}

// A window older than 24h rolls over: the next pull is allowed and restarts
// the count at 1.
func TestEnforceRollsOverExpiredWindow(t *testing.T) {
	db := newTestDB(t)
	u := newUser(t, db, 2)

	old := time.Now().UTC().Add(-25 * time.Hour)
	if err := db.Model(&models.ProxyUser{}).Where("id = ?", u.ID).UpdateColumns(map[string]interface{}{
		"sub_pull_count":        2,
		"sub_pull_window_start": old,
	}).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	if err := Enforce(db, u.ID, 2); err != nil {
		t.Fatalf("pull after window expiry should pass: %v", err)
	}
	var got models.ProxyUser
	if err := db.First(&got, u.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got.SubPullCount != 1 {
		t.Fatalf("count after rollover = %d, want 1", got.SubPullCount)
	}
	if got.SubPullWindowStart == nil || time.Since(got.SubPullWindowStart.UTC()) > time.Minute {
		t.Fatalf("window start not refreshed: %v", got.SubPullWindowStart)
	}
}

// An unlimited user (limit 0 in DB and argument) is never blocked.
func TestEnforceUnlimited(t *testing.T) {
	db := newTestDB(t)
	u := newUser(t, db, 0)
	for i := 0; i < 10; i++ {
		if err := Enforce(db, u.ID, 0); err != nil {
			t.Fatalf("pull %d blocked for unlimited user: %v", i, err)
		}
	}
}
