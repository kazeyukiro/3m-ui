package database

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var GlobalDB *gorm.DB

// attributionGeneration is bumped whenever a table that the traffic collector
// caches (proxy user identities, listeners, listener-user bindings) changes.
// The collector reloads its attribution maps only when this generation moves,
// replacing per-tick full table scans with a single atomic load.
var attributionGeneration atomic.Uint64

func AttributionGeneration() uint64 {
	return attributionGeneration.Load()
}

func InitDB(dbPath string) (result *gorm.DB, initErr error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create database directory: %w", err)
	}
	// The database contains password hashes, proxy credentials and subscription
	// tokens. Do not leave it readable by other local users.
	_ = os.Chmod(dir, 0700)

	dsn := sqliteDSN(dbPath)
	db, err := gorm.Open(sqlite.New(sqlite.Config{DriverName: SQLiteDriverName, DSN: dsn}), &gorm.Config{
		// Info logs every ErrRecordNotFound (e.g. optional panel_settings keys).
		// Warn keeps real SQL failures without flooding journald every tick.
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to sqlite database: %w", err)
	}
	if sqlDB, sqErr := db.DB(); sqErr == nil {
		// Release failed migration handles before boot can roll a restore back.
		defer func() {
			if initErr != nil {
				_ = sqlDB.Close()
			}
		}()
		// Serialize SQLite access; wait up to 8s when config apply holds the lock.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		_, _ = sqlDB.Exec("PRAGMA busy_timeout = 8000")
		// Best-effort conversion of existing databases to WAL. The DSN already
		// requests it for every connection; this also upgrades legacy files.
		_, _ = sqlDB.Exec("PRAGMA journal_mode = WAL")
		_, _ = sqlDB.Exec("PRAGMA synchronous = NORMAL")
	}
	registerAttributionCallbacks(db)
	// Best-effort: file may not exist yet on brand-new installs until first write.
	if _, statErr := os.Stat(dbPath); statErr == nil {
		_ = os.Chmod(dbPath, 0600)
	}

	// Resolve collisions (including soft-deleted rows) before unique indexes.
	if err := dedupeListenerNames(db); err != nil {
		return nil, fmt.Errorf("dedupe listener names: %w", err)
	}
	if err := ensureUniqueSubTokens(db); err != nil {
		return nil, fmt.Errorf("ensure unique sub tokens: %w", err)
	}

	err = db.AutoMigrate(
		&models.User{}, &models.Listener{}, &models.ListenerUser{}, &models.ListenerVersion{},
		&models.ListenerTemplate{}, &models.Subscription{}, &models.AccessToken{}, &models.Config{},
		&models.ProxyUser{}, &models.UserNodeTraffic{}, &models.TrafficRecord{}, &models.PanelSetting{}, &models.RemoteServer{}, &models.RemoteNodeMirror{}, &models.ProxyUserRemoteNode{},
	)
	if err != nil {
		// One more cleanup pass then retry — soft-deleted collisions are the usual cause.
		_ = dedupeListenerNames(db)
		_ = ensureUniqueSubTokens(db)
		if retryErr := db.AutoMigrate(
			&models.User{}, &models.Listener{}, &models.ListenerUser{}, &models.ListenerVersion{},
			&models.ListenerTemplate{}, &models.Subscription{}, &models.AccessToken{}, &models.Config{},
			&models.ProxyUser{}, &models.UserNodeTraffic{}, &models.TrafficRecord{}, &models.PanelSetting{}, &models.RemoteServer{}, &models.RemoteNodeMirror{}, &models.ProxyUserRemoteNode{},
		); retryErr != nil {
			return nil, fmt.Errorf("failed to run database auto-migration: %w (after dedupe retry)", retryErr)
		}
	}

	if err := estimateLegacyNodeUsage(db); err != nil {
		return nil, fmt.Errorf("migrate per-node billing: %w", err)
	}
	if err := backfillTrafficRecordUnix(db); err != nil {
		return nil, fmt.Errorf("backfill traffic record timestamps: %w", err)
	}

	GlobalDB = db
	return db, nil
}

// dedupeListenerNames renames later duplicates (including soft-deleted) so
// AutoMigrate can create uniqueIndex on name without failing panel boot.
func dedupeListenerNames(db *gorm.DB) error {
	if !db.Migrator().HasTable(&models.Listener{}) {
		return nil
	}
	var rows []models.Listener
	// Must include soft-deleted rows: UNIQUE indexes cover the whole table.
	if err := db.Unscoped().Order("id asc").Find(&rows).Error; err != nil {
		return err
	}
	seen := map[string]uint{}
	for _, row := range rows {
		name := row.Name
		if name == "" {
			name = fmt.Sprintf("listener-%d", row.ID)
			if err := db.Unscoped().Model(&models.Listener{}).Where("id = ?", row.ID).Update("name", name).Error; err != nil {
				return err
			}
			seen[name] = row.ID
			continue
		}
		if prev, ok := seen[name]; ok && prev != row.ID {
			newName := fmt.Sprintf("%s-%d", name, row.ID)
			if err := db.Unscoped().Model(&models.Listener{}).Where("id = ?", row.ID).Update("name", newName).Error; err != nil {
				return err
			}
			seen[newName] = row.ID
			continue
		}
		seen[name] = row.ID
	}
	return nil
}

// ensureUniqueSubTokens fills empty tokens and renames duplicate tokens across
// all rows (including soft-deleted) so uniqueIndex on sub_token can be created.
func ensureUniqueSubTokens(db *gorm.DB) error {
	if !db.Migrator().HasTable(&models.ProxyUser{}) {
		return nil
	}
	var rows []models.ProxyUser
	if err := db.Unscoped().Order("id asc").Find(&rows).Error; err != nil {
		return err
	}
	seen := map[string]uint{}
	for _, row := range rows {
		tok := row.SubToken
		needNew := tok == ""
		if !needNew {
			if prev, ok := seen[tok]; ok && prev != row.ID {
				needNew = true
			}
		}
		if needNew {
			var err error
			for attempt := 0; attempt < 8; attempt++ {
				tok, err = randomHexToken(16)
				if err != nil {
					return err
				}
				if _, clash := seen[tok]; !clash {
					break
				}
			}
			if err := db.Unscoped().Model(&models.ProxyUser{}).Where("id = ?", row.ID).Update("sub_token", tok).Error; err != nil {
				return err
			}
		}
		seen[tok] = row.ID
	}
	return nil
}

func randomHexToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Pre-upgrade rows only have raw bytes. Freeze one estimate at the multiplier
// visible on upgrade; never recalculate it when the multiplier changes. A
// single statement and NULL check make this safe to retry after interruption.
func estimateLegacyNodeUsage(db *gorm.DB) error {
	const multiplier = `COALESCE((SELECT MIN(traffic_multiplier,100)
		FROM listeners WHERE id = user_node_traffics.listener_id AND traffic_multiplier > 0),1)`
	return db.Exec(`UPDATE user_node_traffics
		SET billed_upload = CAST(upload_bytes * ` + multiplier + ` + 0.5 AS INTEGER),
			billed_download = CAST(download_bytes * ` + multiplier + ` + 0.5 AS INTEGER),
			billed_estimated = (upload_bytes <> 0 OR download_bytes <> 0)
		WHERE billed_upload IS NULL OR billed_download IS NULL`).Error
}

// registerAttributionCallbacks invalidates the traffic collector's cached
// user/listener attribution maps whenever those tables change.
func registerAttributionCallbacks(db *gorm.DB) {
	bump := func(tx *gorm.DB) {
		if tx == nil || tx.Statement == nil {
			return
		}
		switch tx.Statement.Table {
		case "proxy_users", "listeners", "listener_users":
			attributionGeneration.Add(1)
		}
	}
	_ = db.Callback().Create().After("gorm:create").Register("3mui:attribution_after_create", bump)
	_ = db.Callback().Update().After("gorm:update").Register("3mui:attribution_after_update", bump)
	_ = db.Callback().Delete().After("gorm:delete").Register("3mui:attribution_after_delete", bump)
}

// backfillTrafficRecordUnix populates the indexed created_at_unix column for
// rows written before it existed. The normalization handles both Go
// time.String() text (modernc driver) and RFC3339-style timestamps.
func backfillTrafficRecordUnix(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&models.TrafficRecord{}, "created_at_unix") {
		return nil
	}
	const normalized = `CASE
		WHEN instr(substr(created_at, 20), ' ') > 0 THEN
			substr(created_at, 1, 18 + instr(substr(created_at, 20), ' ')) ||
			substr(created_at, 20 + instr(substr(created_at, 20), ' '), 3) || ':' ||
			substr(created_at, 23 + instr(substr(created_at, 20), ' '), 2)
		ELSE created_at
	END`
	// unixepoch() returns NULL for text SQLite cannot parse. created_at_unix is
	// NOT NULL, so keep those rows at 0 and let the created_at fallback handle them.
	return db.Exec(`UPDATE traffic_records
		SET created_at_unix = COALESCE(CAST(unixepoch(` + normalized + `) AS INTEGER), 0)
		WHERE created_at_unix IS NULL OR created_at_unix = 0`).Error
}
