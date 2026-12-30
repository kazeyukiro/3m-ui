package system

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/url"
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
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		return err
	}
	// Refuse to create a fresh empty DB if the original vanished after Stat.
	uri := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=rw"}
	db, err := sql.Open(database.SQLiteDriverName, uri.String())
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

// WriteZip snapshots a required database and optional Mihomo configuration.
// The caller owns w. Even after all entries were copied, Close can still fail
// while writing the central directory or flushing the last block.
func WriteZip(w io.Writer, paths BackupPaths) (err error) {
	info, err := os.Stat(paths.DatabasePath)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("database is empty or not a regular file")
	}
	dir, err := os.MkdirTemp(filepath.Dir(paths.DatabasePath), ".3m-ui-db-snapshot-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "3m-ui.db")
	if err := snapshotSQLiteDB(paths.DatabasePath, dbPath); err != nil {
		return fmt.Errorf("snapshot database: %w", err)
	}
	zw := zip.NewWriter(w)
	defer func() {
		if closeErr := zw.Close(); err == nil {
			err = closeErr
		}
	}()

	addFile := func(name, path string) error {
		if path == "" {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) && path != dbPath {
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

// writeBackupFile never exposes a partial archive in the list of local backups.
func writeBackupFile(paths BackupPaths, dir string) (string, error) {
	f, err := os.CreateTemp(dir, ".3m-ui-backup-*")
	if err != nil {
		return "", err
	}
	err = WriteZip(f, paths)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func saveBackup(paths BackupPaths, prefix string) (string, error) {
	dir := backupsDirFromDB(paths.DatabasePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	tmp, err := writeBackupFile(paths, dir)
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	id := strings.TrimPrefix(filepath.Base(tmp), ".3m-ui-backup-")
	name := prefix + "-" + time.Now().UTC().Format("20060102T150405Z") + "-" + id + ".zip"
	if err := os.Link(tmp, filepath.Join(dir, name)); err != nil {
		return "", err
	}
	return name, syncDir(dir)
}

// maxMihomoConfigBytes bounds the mihomo-config.yaml entry during restore;
// real configs are far smaller, and this prevents a zip bomb from expanding
// the config entry to hundreds of megabytes on disk.
const maxMihomoConfigBytes = 16 << 20

const sqliteFileMagic = "SQLite format 3\x00"

func fileHasSQLiteMagic(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, len(sqliteFileMagic))
	if _, err := io.ReadFull(f, buf); err != nil {
		return false
	}
	return string(buf) == sqliteFileMagic
}

// streamZipEntryToFile copies one zip entry to dst with a hard extraction cap.
func streamZipEntryToFile(f *zip.File, dst string, limit int64) error {
	if f.UncompressedSize64 > uint64(limit) {
		return fmt.Errorf("%s is too large (%d bytes, limit %d)", f.Name, f.UncompressedSize64, limit)
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(rc, limit+1))
	if copyErr == nil && n > limit {
		copyErr = fmt.Errorf("%s exceeds the %d-byte extraction limit", f.Name, limit)
	}
	if copyErr == nil {
		copyErr = out.Sync()
	}
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		_ = os.Remove(dst)
	}
	return copyErr
}

// extractRestoreZip streams 3m-ui.db and mihomo-config.yaml out of a backup zip
// onto disk without loading either entry into memory.
func extractRestoreZip(zipPath, dbDest, cfgDest string) (bool, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return false, fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()
	var dbFile, cfgFile *zip.File
	for _, f := range zr.File {
		switch f.Name {
		case "3m-ui.db":
			dbFile = f
		case "mihomo-config.yaml":
			cfgFile = f
		}
	}
	if dbFile == nil {
		return false, fmt.Errorf("zip does not contain 3m-ui.db")
	}
	if err := streamZipEntryToFile(dbFile, dbDest, maxRestoreEntryBytes); err != nil {
		return false, fmt.Errorf("read %s in zip: %w", dbFile.Name, err)
	}
	if cfgFile == nil {
		return false, nil
	}
	if err := streamZipEntryToFile(cfgFile, cfgDest, maxMihomoConfigBytes); err != nil {
		return false, fmt.Errorf("read %s in zip: %w", cfgFile.Name, err)
	}
	return true, nil
}
