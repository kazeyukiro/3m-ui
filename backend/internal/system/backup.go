package system

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
)

// BackupPaths holds filesystem locations needed to export a panel snapshot.
type BackupPaths struct {
	DatabasePath string
	MihomoConfig string
}

// WriteZip creates a zip archive containing the SQLite database and Mihomo config
// when present. The caller owns closing the writer.

// snapshotSQLiteDB produces a crash-consistent copy of the live SQLite database
// at dbPath into destPath without stopping the running panel.
//
// The panel's own GORM connection pool keeps the database open and may write to
// it at any moment. A raw file copy of dbPath (the old approach) races with
// those writes and can capture a torn page, and a WAL checkpoint alone is not
// enough — under a busy writer the checkpoint can leave frames in -wal that a
// plain copy never replays. Instead we use SQLite's online backup primitive
// VACUUM INTO, which reads through the WAL and any in-flight transactions to
// produce a self-contained, fully-replayed snapshot. The destination is a
// complete database file, so the backup no longer needs (and must not carry)
// the -wal/-shm sidecars.
func snapshotSQLiteDB(dbPath, destPath string) error {
	if dbPath == "" {
		return fmt.Errorf("database path is empty")
	}
	// VACUUM INTO requires the destination to not already exist.
	if err := os.Remove(destPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("prepare snapshot destination: %w", err)
	}
	// Go through the same driver name gorm uses, so the snapshot path and the
	// ORM connection share one registered driver in both build variants
	// (sqlite_modernc -> modernc "sqlite", default -> mattn "sqlite3").
	db, err := sql.Open(database.SQLiteDriverName, dbPath)
	if err != nil {
		return fmt.Errorf("open live database: %w", err)
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA busy_timeout=5000`); err != nil {
		return fmt.Errorf("set busy_timeout: %w", err)
	}
	// VACUUM INTO takes a filename literal, not a bind parameter.
	if _, err := db.Exec(fmt.Sprintf("VACUUM INTO %s", sqliteQuotePath(destPath))); err != nil {
		return fmt.Errorf("vacuum into %s: %w", destPath, err)
	}
	return nil
}

// sqliteQuotePath quotes a filesystem path as a single-quoted SQLite string
// literal, escaping embedded single quotes per SQLite string rules.
func sqliteQuotePath(p string) string {
	return "'" + strings.ReplaceAll(p, "'", "''") + "'"
}

func WriteZip(w io.Writer, paths BackupPaths) error {
	dbPath := paths.DatabasePath
	// Snapshot the live database into a temp file so the zip carries a
	// crash-consistent copy instead of whatever bytes the open file happened to
	// expose mid-write. If the db file is absent we keep dbPath as-is (addFile
	// skips a missing file), preserving the previous best-effort behavior.
	if dbPath != "" {
		if _, err := os.Stat(dbPath); err == nil {
			// Unique destination: two concurrent exports used to share
			// "<db>.backup-snapshot" and delete each other's file mid-VACUUM.
			snapFile, terr := os.CreateTemp(filepath.Dir(dbPath), ".3m-ui-db-snapshot-*")
			if terr != nil {
				return fmt.Errorf("create snapshot path: %w", terr)
			}
			snap := snapFile.Name()
			_ = snapFile.Close()
			if serr := snapshotSQLiteDB(dbPath, snap); serr != nil {
				_ = os.Remove(snap)
				return fmt.Errorf("snapshot database: %w", serr)
			}
			defer os.Remove(snap)
			dbPath = snap
		}
	}
	zw := zip.NewWriter(w)
	defer zw.Close()

	addFile := func(name, path string) error {
		if path == "" {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("%s is a directory", path)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = name
		hdr.Method = zip.Deflate
		out, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, f)
		return err
	}

	if err := addFile("3m-ui.db", dbPath); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	// No longer bundling 3m-ui.db-wal / 3m-ui.db-shm: the VACUUM INTO snapshot is
	// already self-contained (WAL replayed into the main file), so the sidecars
	// would be dead weight. They were previously bundled but never restored,
	// which silently dropped any un-checkpointed writes on restore.
	if err := addFile("mihomo-config.yaml", paths.MihomoConfig); err != nil {
		return fmt.Errorf("mihomo config: %w", err)
	}
	meta, err := zw.Create("backup-meta.txt")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(meta, "created_at=%s\nsource=3m-ui\n", time.Now().UTC().Format(time.RFC3339))
	return err
}

// RestoreResult carries forward what was actually written so the API layer
// can surface warnings to the operator (e.g. mihomo config silently dropped
// when the panel has no mihomo.config path configured).
type RestoreResult struct {
	DatabasePath     string // absolute path of the restored SQLite file
	MihomoConfigPath string // non-empty if mihomo config was restored
	MihomoSkipped    bool   // true if zip contained mihomo-config.yaml but mihomoCfgPath was empty
}

// RestoreDatabase replaces the live SQLite file with the provided content.
// The content may be:
//   - A raw SQLite database file (e.g. 3m-ui.db)
//   - A zip archive exported by ExportBackup (containing 3m-ui.db + mihomo-config.yaml)
//
// The caller MUST restart the panel process after this returns — the running
// GORM connection pool still holds the old (now-unlinked) SQLite inode, and
// every subsequent write goes to that orphaned inode (silently lost on next
// restart). See api.go RestoreDatabase handler which triggers an os.Exit.
//
// Side effects:
//   - Validates the SQLite magic header ("SQLite format 3\0") before rename
//     so a corrupt or non-DB upload fails loudly instead of breaking the boot.
//   - Removes any stale -journal / -wal / -shm siblings of the DB so SQLite
//     doesn't roll back the just-restored file to a stale transaction state.
func RestoreDatabase(dbPath, mihomoCfgPath string, r io.Reader) (RestoreResult, error) {
	result := RestoreResult{DatabasePath: dbPath}
	if dbPath == "" {
		return result, fmt.Errorf("database path is empty")
	}
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return result, err
	}

	// Read the uploaded content into memory to detect format.
	// We already enforce a 128 MiB upload limit in the API handler.
	raw, err := io.ReadAll(io.LimitReader(r, 128<<20))
	if err != nil {
		return result, fmt.Errorf("read upload: %w", err)
	}

	// Check if it's a zip file (PK magic).
	var dbContent, mihomoCfg []byte
	if len(raw) >= 4 && raw[0] == 0x50 && raw[1] == 0x4B && raw[2] == 0x03 && raw[3] == 0x04 {
		// Zip archive — extract 3m-ui.db from it.
		dbContent, mihomoCfg, err = extractDBFromZip(raw)
		if err != nil {
			return result, fmt.Errorf("extract from zip: %w", err)
		}
	} else {
		// Raw SQLite database file.
		dbContent = raw
	}

	if len(dbContent) == 0 {
		return result, fmt.Errorf("backup file is empty or does not contain a database")
	}

	// A foreign panel backup is a valid SQLite file, but restoring it here
	// would replace this panel's whole database. Reject it with a clear hint
	// pointing at the append-only migration endpoint.
	if err := guardForeignBackup(dbContent); err != nil {
		return result, err
	}

	// Validate the SQLite magic header. SQLite files always start with the
	// 16-byte string "SQLite format 3\0". Rejecting non-DB uploads here
	// prevents the panel from boot-looping on a corrupt restore.
	const sqliteMagic = "SQLite format 3\x00"
	if len(dbContent) < len(sqliteMagic) || string(dbContent[:len(sqliteMagic)]) != sqliteMagic {
		return result, fmt.Errorf("not a valid SQLite database: missing magic header")
	}

	tmpFile, terr := os.CreateTemp(dir, ".3m-ui-restore-*")
	if terr != nil {
		return result, fmt.Errorf("create restore temp file: %w", terr)
	}
	tmp := tmpFile.Name()
	// Clean up the temp file on any failure path. If Rename succeeds the temp
	// no longer exists, so Remove is a no-op (its error is intentionally
	// discarded — the only failure mode is "not found", which is expected).
	defer os.Remove(tmp)
	if _, err := tmpFile.Write(dbContent); err != nil {
		_ = tmpFile.Close()
		return result, err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return result, err
	}
	if err := tmpFile.Close(); err != nil {
		return result, err
	}
	if err := os.Rename(tmp, dbPath); err != nil {
		return result, err
	}

	// Remove stale SQLite auxiliary files so they don't roll back the
	// just-restored DB. SQLite recreates these on next open as needed.
	// Errors are ignored — "not exist" is the common case.
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		_ = os.Remove(dbPath + suffix)
	}

	// Restore mihomo-config.yaml if the zip contained it and the path is set.
	if len(mihomoCfg) > 0 {
		if mihomoCfgPath == "" {
			result.MihomoSkipped = true
		} else {
			cfgDir := filepath.Dir(mihomoCfgPath)
			_ = os.MkdirAll(cfgDir, 0o750)
			cfgFile, terr := os.CreateTemp(cfgDir, ".mihomo-restore-*")
			if terr != nil {
				return result, fmt.Errorf("create mihomo config temp: %w", terr)
			}
			cfgTmp := cfgFile.Name()
			defer os.Remove(cfgTmp)
			if _, err := cfgFile.Write(mihomoCfg); err != nil {
				_ = cfgFile.Close()
				return result, fmt.Errorf("write mihomo config: %w", err)
			}
			if err := cfgFile.Close(); err != nil {
				return result, fmt.Errorf("close mihomo config: %w", err)
			}
			if err := os.Rename(cfgTmp, mihomoCfgPath); err != nil {
				return result, fmt.Errorf("rename mihomo config: %w", err)
			}
			result.MihomoConfigPath = mihomoCfgPath
		}
	}
	return result, nil
}

// maxRestoreEntryBytes caps a single uncompressed entry inside an uploaded
// backup zip. The upload itself is limited to 128 MiB, but a zip bomb can
// expand those bytes to gigabytes; io.ReadAll on such an entry used to OOM the
// panel. 512 MiB is far above any real panel database.
const maxRestoreEntryBytes = 512 << 20

// readZipEntry reads one entry with a hard size bound. The declared
// UncompressedSize64 is checked first (cheap), then the reader is wrapped in a
// LimitReader because a malicious archive can understate the header value.
func readZipEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxRestoreEntryBytes {
		return nil, fmt.Errorf("%s is too large (%d bytes, limit %d)", f.Name, f.UncompressedSize64, maxRestoreEntryBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxRestoreEntryBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxRestoreEntryBytes {
		return nil, fmt.Errorf("%s exceeds the %d-byte extraction limit", f.Name, int64(maxRestoreEntryBytes))
	}
	return data, nil
}

// extractDBFromZip reads a zip archive and returns the contents of
// 3m-ui.db and mihomo-config.yaml (if present).
func extractDBFromZip(raw []byte) (dbContent, mihomoCfg []byte, err error) {
	zr, zErr := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if zErr != nil {
		return nil, nil, fmt.Errorf("open zip: %w", zErr)
	}
	for _, f := range zr.File {
		switch f.Name {
		case "3m-ui.db":
			dbContent, err = readZipEntry(f)
			if err != nil {
				return nil, nil, fmt.Errorf("read %s in zip: %w", f.Name, err)
			}
		case "mihomo-config.yaml":
			mihomoCfg, err = readZipEntry(f)
			if err != nil {
				return nil, nil, fmt.Errorf("read %s in zip: %w", f.Name, err)
			}
		}
	}
	if dbContent == nil {
		return nil, nil, fmt.Errorf("zip does not contain 3m-ui.db")
	}
	return dbContent, mihomoCfg, nil
}
