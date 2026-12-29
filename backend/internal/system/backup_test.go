package system

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
)

// Use the same schema and driver as the installed panel, including migrations.
func panelSnapshot(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "panel.db")
	db, err := database.InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	return mustRead(t, path)
}

func TestRestoreDatabase_RejectsNonSQLiteUpload(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	// Upload a plain text file — should fail at magic-header check.
	_, err := RestoreDatabase(dbPath, "", bytes.NewReader([]byte("hello world this is not a SQLite file")))
	if err == nil {
		t.Fatal("expected error for non-SQLite upload, got nil")
	}
}

func TestRestoreDatabase_RejectsEmptyUpload(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	_, err := RestoreDatabase(dbPath, "", bytes.NewReader(nil))
	if err == nil {
		t.Fatal("expected error for empty upload, got nil")
	}
}

func TestRestoreDatabase_AcceptsRawSQLiteAndRemovesWalShm(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	// Pre-create stale WAL/SHM siblings to simulate a panel that crashed mid-txn.
	if err := os.WriteFile(dbPath+"-wal", []byte("stale-wal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath+"-shm", []byte("stale-shm"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath+"-journal", []byte("stale-journal"), 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := RestoreDatabase(dbPath, "", bytes.NewReader(panelSnapshot(t)))
	if err != nil {
		t.Fatalf("RestoreDatabase: %v", err)
	}
	if result.DatabasePath != dbPath {
		t.Errorf("DatabasePath = %q, want %q", result.DatabasePath, dbPath)
	}
	// WAL/SHM/journal siblings must be removed so SQLite doesn't roll back.
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(dbPath + suffix); !os.IsNotExist(err) {
			t.Errorf("stale %s should have been removed", suffix)
		}
	}
	// Restored DB file should contain the magic header.
	got, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got[:16]) != "SQLite format 3\x00" {
		t.Errorf("restored DB missing SQLite magic, got %q", string(got[:16]))
	}
}

func TestRestoreDatabase_RestoresMihomoConfigFromZip(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	mihomoPath := filepath.Join(dir, "mihomo.yaml")

	// Build a zip containing 3m-ui.db + mihomo-config.yaml.
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	dbContent := panelSnapshot(t)
	if w, err := zw.Create("3m-ui.db"); err != nil {
		t.Fatal(err)
	} else if _, err := w.Write(dbContent); err != nil {
		t.Fatal(err)
	}
	if w, err := zw.Create("mihomo-config.yaml"); err != nil {
		t.Fatal(err)
	} else if _, err := w.Write([]byte("proxies: []\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	result, err := RestoreDatabase(dbPath, mihomoPath, bytes.NewReader(zipBuf.Bytes()))
	if err != nil {
		t.Fatalf("RestoreDatabase: %v", err)
	}
	if result.MihomoConfigPath != mihomoPath {
		t.Errorf("MihomoConfigPath = %q, want %q", result.MihomoConfigPath, mihomoPath)
	}
	got, err := os.ReadFile(mihomoPath)
	if err != nil {
		t.Fatalf("mihomo config not restored: %v", err)
	}
	if string(got) != "proxies: []\n" {
		t.Errorf("mihomo config content = %q, want 'proxies: []'", string(got))
	}
}

func TestRestoreDatabase_MihomoSkippedWhenPathEmpty(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	if w, err := zw.Create("3m-ui.db"); err != nil {
		t.Fatal(err)
	} else if _, err := w.Write(panelSnapshot(t)); err != nil {
		t.Fatal(err)
	}
	if w, err := zw.Create("mihomo-config.yaml"); err != nil {
		t.Fatal(err)
	} else if _, err := w.Write([]byte("proxies: []\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	result, err := RestoreDatabase(dbPath, "", bytes.NewReader(zipBuf.Bytes()))
	if err != nil {
		t.Fatalf("RestoreDatabase: %v", err)
	}
	if !result.MihomoSkipped {
		t.Errorf("MihomoSkipped should be true when mihomoCfgPath is empty")
	}
	if result.MihomoConfigPath != "" {
		t.Errorf("MihomoConfigPath should be empty, got %q", result.MihomoConfigPath)
	}
}

// TestCleanupLocalBackups_KeepAlwaysProtectsNewest verifies the AND semantics:
// when both keep and older_than_days are set, the newest `keep` entries survive
// even if they're all older than the age threshold. Pre-fix this would delete
// ALL backups when they were all older than `older_than_days`, losing every
// snapshot the operator had.
func TestCleanupLocalBackups_KeepAlwaysProtectsNewest(t *testing.T) {
	dir := t.TempDir()
	// Create 3 backups all 10 days old (older than older_than_days=7).
	oldTime := time.Now().UTC().Add(-10 * 24 * time.Hour)
	for i := 0; i < 3; i++ {
		name := filepath.Join(dir, oldTime.Add(time.Duration(i)*time.Second).Format("20060102T150405Z")+"-100.tar.gz")
		if err := os.WriteFile(name, []byte("backup"+string(rune('0'+i))), 0o600); err != nil {
			t.Fatal(err)
		}
		// Override mtime to force "old".
		if err := os.Chtimes(name, oldTime, oldTime.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	// keep=3, older_than_days=7: with AND semantics, the 3 newest are
	// protected even though all are older than 7 days. 0 should be deleted.
	deleted, kept, _, err := cleanupLocalBackups(dir, 3, 7)
	if err != nil {
		t.Fatalf("cleanupLocalBackups: %v", err)
	}
	if len(deleted) != 0 {
		t.Errorf("expected 0 deletions (keep=3 protects newest 3 even when older than age), got %d: %v", len(deleted), deleted)
	}
	if kept != 3 {
		t.Errorf("expected 3 kept, got %d", kept)
	}
}

func TestCleanupLocalBackups_KeepOnlyDeletesBeyondKeep(t *testing.T) {
	dir := t.TempDir()
	// 5 backups, newest first by mtime.
	for i := 0; i < 5; i++ {
		name := filepath.Join(dir, time.Now().UTC().Add(-time.Duration(i)*time.Hour).Format("20060102T150405Z")+"-100.tar.gz")
		if err := os.WriteFile(name, []byte("backup"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// keep=2 only: delete entries with index >= 2 (3 deletions).
	deleted, kept, _, err := cleanupLocalBackups(dir, 2, 0)
	if err != nil {
		t.Fatalf("cleanupLocalBackups: %v", err)
	}
	if len(deleted) != 3 {
		t.Errorf("expected 3 deletions (keep=2 → delete 3 oldest), got %d", len(deleted))
	}
	if kept != 2 {
		t.Errorf("expected 2 kept, got %d", kept)
	}
}

func TestCleanupLocalBackups_AgeOnlyDeletesOld(t *testing.T) {
	dir := t.TempDir()
	// 1 recent + 1 old (10 days ago).
	now := time.Now().UTC()
	recentName := filepath.Join(dir, now.Format("20060102T150405Z")+"-100.tar.gz")
	oldName := filepath.Join(dir, now.Add(-10*24*time.Hour).Format("20060102T150405Z")+"-100.tar.gz")
	if err := os.WriteFile(recentName, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldName, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldName, now.Add(-10*24*time.Hour), now.Add(-10*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// older_than_days=7 only (keep=0): delete entries older than 7 days (1 deletion).
	deleted, kept, _, err := cleanupLocalBackups(dir, 0, 7)
	if err != nil {
		t.Fatalf("cleanupLocalBackups: %v", err)
	}
	if len(deleted) != 1 {
		t.Errorf("expected 1 deletion (old backup), got %d", len(deleted))
	}
	if kept != 1 {
		t.Errorf("expected 1 kept (recent backup), got %d", kept)
	}
}

// extractDBFromZip used to io.ReadAll every entry, so a zip whose compressed
// size fits the 128 MiB upload cap could expand until the panel was OOM-killed.
func TestReadZipEntryRejectsDeclaredOversize(t *testing.T) {
	f := &zip.File{FileHeader: zip.FileHeader{
		Name:               "3m-ui.db",
		UncompressedSize64: maxRestoreEntryBytes + 1,
	}}
	if _, err := readZipEntry(f); err == nil {
		t.Fatal("expected an oversized zip entry to be rejected")
	}
}

func TestReadZipEntryAcceptsNormalEntry(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("3m-ui.db")
	if err != nil {
		t.Fatal(err)
	}
	want := panelSnapshot(t)
	if _, err := w.Write(want); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := readZipEntry(zr.File[0])
	if err != nil {
		t.Fatalf("normal entry rejected: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("entry content mismatch: got %d bytes, want %d", len(got), len(want))
	}
}

// Concurrent exports must not share one snapshot path.
func TestWriteZipConcurrentExportsUseDistinctSnapshots(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "panel.db")
	src, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open source db: %v", err)
	}
	defer src.Close()
	if _, err := src.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		t.Fatalf("set WAL: %v", err)
	}
	if _, err := src.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := src.Exec(`INSERT INTO t (v) VALUES ('keep-me')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	// Both exports must be able to finish; a shared "<db>.backup-snapshot"
	// made one of them fail or capture a half-written file.
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			var buf bytes.Buffer
			errs <- WriteZip(&buf, BackupPaths{DatabasePath: dbPath})
		}()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent WriteZip failed: %v", err)
		}
	}
}

type endRecordFailure struct{ reached bool }

func (w *endRecordFailure) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("PK\x05\x06")) {
		w.reached = true
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

func TestBackupRequiresDatabaseAndFinalWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.db")
	if err := WriteZip(io.Discard, BackupPaths{DatabasePath: path}); err == nil {
		t.Fatal("missing database accepted")
	}
	if err := os.WriteFile(path, panelSnapshot(t), 0600); err != nil {
		t.Fatal(err)
	}
	fail := &endRecordFailure{}
	if err := WriteZip(fail, BackupPaths{DatabasePath: path}); !fail.reached || !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("final write reached=%v, err=%v", fail.reached, err)
	}
}

func TestRestoreRejectsBadSchemasAndCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.db")
	raw := panelSnapshot(t)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	_, unknown := newSQLiteFile(t, "create table other(id integer)")
	_, missing := newSQLiteFile(t, "create table listeners(name,protocol,config)", "create table proxy_users(username,uuid)")
	future := bytes.Clone(raw)
	future[63] = 1 // SQLite's big-endian user_version header
	for name, candidate := range map[string][]byte{"truncated": raw[:128], "unknown": unknown, "missing": missing, "future": future} {
		t.Run(name, func(t *testing.T) {
			if _, err := RestoreDatabase(path, "", bytes.NewReader(candidate)); !errors.Is(err, errInvalidBackup) {
				t.Fatalf("unexpected error %v", err)
			}
			if !bytes.Equal(mustRead(t, path), raw) {
				t.Fatal("original DB changed")
			}
		})
	}
}

func stageFixture(t *testing.T) (BackupPaths, []byte, []byte) {
	t.Helper()
	dir := t.TempDir()
	raw := panelSnapshot(t)
	db := filepath.Join(dir, "panel.db")
	cfg := filepath.Join(dir, "mihomo.yaml")
	if err := os.WriteFile(db, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("mode: rule\n"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := BackupPaths{db, cfg}
	var buf bytes.Buffer
	if err := WriteZip(&buf, paths); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("mode: direct\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return paths, raw, buf.Bytes()
}

func TestRestoreQueueKeepsLiveConnectionsUntilStartup(t *testing.T) {
	paths, raw, zipData := stageFixture(t)
	pool, err := sql.Open(database.SQLiteDriverName, paths.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Ping(); err != nil {
		t.Fatal(err)
	}
	result, err := queueRestore(paths, bytes.NewReader(zipData))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queueRestore(paths, bytes.NewReader(zipData)); !errors.Is(err, errRestorePending) {
		t.Fatalf("duplicate queue: %v", err)
	}
	if !bytes.Equal(raw, mustRead(t, paths.DatabasePath)) {
		t.Fatal("changed live database")
	}
	if _, err := pool.Exec("INSERT INTO panel_settings (key,value) VALUES ('before-restore','saved')"); err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPendingRestore(paths, func() error { return ValidateRestoreDB(paths.DatabasePath) }, func() {}); err != nil {
		t.Fatal(err)
	}
	status, err := latestRestore(paths.DatabasePath)
	if err != nil || status.ID != result.ID || status.Status != "succeeded" {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if string(mustRead(t, paths.MihomoConfig)) != "mode: rule\n" {
		t.Fatal("YAML not restored")
	}
	prev := mustRead(t, filepath.Join(backupsDirFromDB(paths.DatabasePath), status.Backup))
	prior := filepath.Join(t.TempDir(), "prev.db")
	if _, err := RestoreDatabase(prior, "", bytes.NewReader(prev)); err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open(database.SQLiteDriverName, prior)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	var value string
	if err := old.QueryRow("SELECT value FROM panel_settings WHERE key='before-restore'").Scan(&value); err != nil || value != "saved" {
		t.Fatalf("lost write before cutover: %v", err)
	}
}

func TestRestoreRollsBackPair(t *testing.T) {
	for _, failure := range []string{"directory", "interrupted", "startup", "disk-full", "rename-failure"} {
		t.Run(failure, func(t *testing.T) {
			paths, raw, zipData := stageFixture(t)
			if failure == "directory" {
				if _, err := RestoreDatabase(paths.DatabasePath, t.TempDir(), bytes.NewReader(zipData)); err == nil || !strings.Contains(err.Error(), "rename mihomo config") {
					t.Fatalf("expected destination failure: %v", err)
				}
			} else {
				r, err := queueRestore(paths, bytes.NewReader(zipData))
				if err != nil {
					t.Fatal(err)
				}
				if failure == "interrupted" {
					j := restoreJournal{restoreStatus: restoreStatus{ID: r.ID}}
					if err := r.prepare(paths, &j); err != nil {
						t.Fatal(err)
					}
					if err := r.switchFiles(j, publishFile); err != nil {
						t.Fatal(err)
					}
				}
				attempts := 0
				open := func() error {
					attempts++
					if attempts == 1 && failure == "startup" {
						return errors.New("migration failed")
					}
					return ValidateRestoreDB(paths.DatabasePath)
				}
				configAttempted := false
				publishConfig := func(path string, data []byte) error {
					configAttempted = true
					switch failure {
					case "disk-full":
						return syscall.ENOSPC
					case "rename-failure":
						return &os.LinkError{Op: "rename", Old: "candidate.yaml", New: path, Err: syscall.EACCES}
					}
					return publishFile(path, data)
				}
				if err := applyRestore(paths, open, func() {}, publishConfig); err != nil {
					t.Fatal(err)
				}
				if failure != "interrupted" && !configAttempted {
					t.Fatal("did not reach YAML replacement")
				}
				status, err := latestRestore(paths.DatabasePath)
				if err != nil || status.Status != "failed" {
					t.Fatalf("status=%+v err=%v", status, err)
				}
			}
			if !bytes.Equal(mustRead(t, paths.DatabasePath), raw) {
				t.Fatal("original database changed")
			}
			if string(mustRead(t, paths.MihomoConfig)) != "mode: direct\n" {
				t.Fatal("original config changed")
			}
		})
	}
}

func TestRestoreRejectsMalformedYAMLBeforeQueue(t *testing.T) {
	paths, raw, _ := stageFixture(t)
	invalid := filepath.Join(t.TempDir(), "invalid.yaml")
	if err := os.WriteFile(invalid, []byte("listeners: [unclosed"), 0600); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := WriteZip(&archive, BackupPaths{paths.DatabasePath, invalid}); err != nil {
		t.Fatal(err)
	}
	if _, err := queueRestore(paths, &archive); !errors.Is(err, errInvalidBackup) {
		t.Fatalf("expected YAML validation error, got %v", err)
	}
	if !bytes.Equal(mustRead(t, paths.DatabasePath), raw) {
		t.Fatal("original DB changed")
	}
	if status, err := latestRestore(paths.DatabasePath); err != nil || status.Status != "none" {
		t.Fatalf("unexpected status: %+v %v", status, err)
	}
}

func TestRestoreCommittedBeforeCleanupIsNeverRolledBack(t *testing.T) {
	paths, _, archive := stageFixture(t)
	r, err := queueRestore(paths, bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	j := restoreJournal{restoreStatus: restoreStatus{ID: r.ID}}
	if err := r.prepare(paths, &j); err != nil {
		t.Fatal(err)
	}
	if err := r.switchFiles(j, publishFile); err != nil {
		t.Fatal(err)
	}
	marker := paths.DatabasePath + ".restore-status.json"
	if err := os.WriteFile(marker, []byte("{incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := applyRestore(paths, nil, nil, publishFile); err == nil {
		t.Fatal("unreadable commit record did not stop recovery")
	}
	if _, err := os.Stat(paths.DatabasePath + ".old-" + r.ID); err != nil {
		t.Fatal("lost rollback copy")
	}
	j.Status = "succeeded"
	if err := writeJSON(marker, j.restoreStatus); err != nil {
		t.Fatal(err)
	}
	if err := applyRestore(paths, nil, nil, publishFile); err != nil {
		t.Fatal(err)
	}
	if string(mustRead(t, paths.MihomoConfig)) != "mode: rule\n" {
		t.Fatal("rolled back committed data")
	}
}
