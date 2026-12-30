package system

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/migration"
	"gopkg.in/yaml.v3"
)

var (
	errInvalidBackup  = errors.New("invalid backup")
	errPublished      = errors.New("file published, directory sync failed")
	errRestorePending = errors.New("a restore is already pending")
)

// ValidateRestoreDB checks an isolated snapshot without running migrations or
// creating missing tables. Existing 3m-ui versions use SQLite user_version 0.
// Require the core data model but allow new optional columns to be migrated.
func ValidateRestoreDB(path string) error {
	db, err := database.OpenReadOnly(path)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	var integrity string
	if err := pool.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("database integrity check failed: %s", integrity)
	}
	source, err := migration.DetectDatabase(pool)
	if err != nil {
		return err
	}
	switch source {
	case migration.SourceXUI, migration.SourceSUI:
		return fmt.Errorf("%w: this file is a %s panel backup; use migration import instead of Restore", ErrForeignBackup, source)
	case migration.SourceSelf:
	default:
		return errors.New("unrecognized 3m-ui database")
	}
	var version int
	if err := pool.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 0 {
		return fmt.Errorf("unsupported database version %d", version)
	}
	for _, query := range []string{
		"SELECT id,username,password_hash,role FROM users LIMIT 0",
		"SELECT id,name,protocol,config,port FROM listeners LIMIT 0",
		"SELECT id,username,uuid,password_encrypted FROM proxy_users LIMIT 0",
		"SELECT listener_id,proxy_user_id FROM listener_users LIMIT 0",
		"SELECT key,value FROM panel_settings LIMIT 0",
	} {
		rows, err := pool.Query(query)
		if err != nil {
			return fmt.Errorf("incompatible 3m-ui schema: %w", err)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

type RestoreResult struct {
	ID               string `json:"restore_id"`
	DatabasePath     string `json:"path"`
	MihomoConfigPath string `json:"mihomo_config"`
	MihomoSkipped    bool   `json:"mihomo_skipped"`
}

type restoreStatus struct {
	ID     string `json:"restore_id"`
	Status string `json:"status"`
	Backup string `json:"backup,omitempty"`
	Error  string `json:"error,omitempty"`
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Install a fully written file using the destination filesystem. The config and
// DB can be on different volumes. Flushing the directory persists the rename.
func publishFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".3m-ui-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	if err := syncDir(dir); err != nil {
		return fmt.Errorf("%w: %w", errPublished, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return publishFile(path, raw)
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func checkMihomoConfig(raw []byte, path string) error {
	var doc map[string]any
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&doc); err != nil || doc == nil || dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("%w: invalid Mihomo YAML", errInvalidBackup)
	}
	if path == "" {
		return nil
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("rename mihomo config: destination is not a regular file")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Only publish a request after BOTH candidates have passed validation. A
// non-empty pending directory cannot be replaced by a simultaneous upload.
func queueRestore(paths BackupPaths, r io.Reader) (RestoreResult, error) {
	dbPath := paths.DatabasePath
	result := RestoreResult{ID: rand.Text(), DatabasePath: dbPath}
	if dbPath == "" {
		return result, errors.New("database path is empty")
	}
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return result, err
	}
	tmp, err := os.MkdirTemp(dir, ".3m-ui-restore-*")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(tmp)

	// Stream the upload into a temp file on the database filesystem (avoiding
	// /tmp tmpfs and keeping the whole archive out of the Go heap).
	uploadPath := filepath.Join(tmp, "upload")
	upload, err := os.OpenFile(uploadPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return result, err
	}
	written, copyErr := io.Copy(upload, io.LimitReader(r, maxRestoreDatabaseBytes+1))
	if syncErr := upload.Sync(); copyErr == nil {
		copyErr = syncErr
	}
	if closeErr := upload.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return result, copyErr
	}
	if written > maxRestoreDatabaseBytes {
		return result, fmt.Errorf("%w: upload exceeds 128 MiB", errInvalidBackup)
	}
	if written == 0 {
		return result, fmt.Errorf("%w: upload is empty", errInvalidBackup)
	}

	candidate := filepath.Join(tmp, "candidate.db")
	cfgPath := filepath.Join(tmp, "candidate.yaml")
	hasCfg := false
	head := make([]byte, 4)
	hf, err := os.Open(uploadPath)
	if err != nil {
		return result, err
	}
	_, _ = io.ReadFull(hf, head)
	_ = hf.Close()

	if head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04 {
		hasCfg, err = extractRestoreZip(uploadPath, candidate, cfgPath)
		if err != nil {
			return result, fmt.Errorf("%w: extract from zip: %w", errInvalidBackup, err)
		}
	} else {
		if err := os.Rename(uploadPath, candidate); err != nil {
			return result, err
		}
		if !fileHasSQLiteMagic(candidate) {
			return result, fmt.Errorf("%w: not a valid SQLite database", errInvalidBackup)
		}
	}

	if err := ValidateRestoreDB(candidate); err != nil {
		return result, fmt.Errorf("%w: %w", errInvalidBackup, err)
	}
	if hasCfg {
		cfg, readErr := os.ReadFile(cfgPath)
		if readErr != nil {
			return result, readErr
		}
		if int64(len(cfg)) > maxMihomoConfigBytes {
			return result, fmt.Errorf("%w: mihomo config too large", errInvalidBackup)
		}
		if err := checkMihomoConfig(cfg, paths.MihomoConfig); err != nil {
			return result, err
		}
		if paths.MihomoConfig == "" {
			result.MihomoSkipped = true
		} else {
			result.MihomoConfigPath = paths.MihomoConfig
		}
	}
	if err := writeJSON(filepath.Join(tmp, "request.json"), result); err != nil {
		return result, err
	}
	if err := os.Rename(tmp, dbPath+".restore"); err != nil {
		if _, e := os.Stat(dbPath + ".restore"); e == nil {
			return result, errRestorePending
		}
		return result, err
	}
	if err := syncDir(dir); err != nil {
		_ = os.RemoveAll(dbPath + ".restore")
		return result, err
	}
	return result, nil
}

// RestoreDatabase is the offline entry point. A running server queues the
// restore instead, and never renames a database underneath its connection pool.
func RestoreDatabase(dbPath, mihomoCfgPath string, r io.Reader) (RestoreResult, error) {
	paths := BackupPaths{dbPath, mihomoCfgPath}
	result, err := queueRestore(paths, r)
	if err != nil {
		return result, err
	}
	return result, applyRestore(paths, nil, nil, publishFile)
}

// A journal exists before the first live rename. For each original file, its
// presence bit distinguishes "never existed" from "already rolled back".
type restoreJournal struct {
	restoreStatus
	Present []bool `json:"present"`
}

func (r RestoreResult) targets() []string {
	db := r.DatabasePath
	files := []string{db, db + "-wal", db + "-shm", db + "-journal"}
	if r.MihomoConfigPath != "" {
		files = append(files, r.MihomoConfigPath)
	}
	return files
}

func (r RestoreResult) prepare(paths BackupPaths, j *restoreJournal) error {
	if r.MihomoConfigPath != "" && r.MihomoConfigPath != paths.MihomoConfig {
		return errors.New("Mihomo config path changed during pending restore")
	}
	dir := r.DatabasePath + ".restore"
	if err := ValidateRestoreDB(filepath.Join(dir, "candidate.db")); err != nil {
		return err
	}
	if r.MihomoConfigPath != "" {
		content, err := os.ReadFile(filepath.Join(dir, "candidate.yaml"))
		if err != nil {
			return err
		}
		if err := checkMihomoConfig(content, r.MihomoConfigPath); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(r.MihomoConfigPath), 0750); err != nil {
			return err
		}
	}
	if _, err := os.Stat(r.DatabasePath); err == nil {
		j.Backup, err = saveBackup(paths, "pre-restore")
		if err != nil {
			return fmt.Errorf("save pre-restore backup: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, path := range r.targets() {
		info, err := os.Lstat(path)
		if err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("restore target %s is not a regular file", path)
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		j.Present = append(j.Present, err == nil)
	}
	return writeJSON(filepath.Join(dir, "journal.json"), j)
}

func (r RestoreResult) switchFiles(j restoreJournal, publishConfig func(string, []byte) error) error {
	dir := r.DatabasePath + ".restore"
	for i, path := range r.targets() {
		if !j.Present[i] {
			continue
		}
		if err := os.Rename(path, path+".old-"+r.ID); err != nil {
			return err
		}
		if err := syncDir(filepath.Dir(path)); err != nil {
			return err
		}
	}
	if err := os.Rename(filepath.Join(dir, "candidate.db"), r.DatabasePath); err != nil {
		return err
	}
	if err := syncDir(filepath.Dir(r.DatabasePath)); err != nil {
		return err
	}
	if r.MihomoConfigPath != "" {
		cfg, err := os.ReadFile(filepath.Join(dir, "candidate.yaml"))
		if err != nil {
			return err
		}
		if err := publishConfig(r.MihomoConfigPath, cfg); err != nil {
			return fmt.Errorf("rename mihomo config: %w", err)
		}
	}
	return nil
}

func (r RestoreResult) rollback(j restoreJournal) error {
	if len(j.Present) != len(r.targets()) {
		return errors.New("invalid restore journal")
	}
	for i, path := range r.targets() {
		var err error
		if j.Present[i] {
			err = os.Rename(path+".old-"+r.ID, path)
			if os.IsNotExist(err) {
				// An original that was never moved, or was already recovered.
				_, err = os.Stat(path)
			}
		} else {
			err = os.Remove(path)
			if os.IsNotExist(err) {
				err = nil
			}
		}
		if err != nil {
			return err
		}
		if err := syncDir(filepath.Dir(path)); err != nil {
			return err
		}
	}
	return nil
}

func pendingRequest(db string) (RestoreResult, error) {
	var r RestoreResult
	err := readJSON(filepath.Join(db+".restore", "request.json"), &r)
	if err == nil && (r.DatabasePath != db || r.ID == "" || strings.ContainsAny(r.ID, "/\\.")) {
		err = errors.New("invalid restore request")
	}
	return r, err
}

func latestRestore(db string) (restoreStatus, error) {
	var status restoreStatus
	if err := readJSON(db+".restore-status.json", &status); err != nil && !os.IsNotExist(err) {
		return status, err
	}
	if r, err := pendingRequest(db); err == nil && status.ID != r.ID {
		return restoreStatus{ID: r.ID, Status: "queued"}, nil
	} else if err != nil && !os.IsNotExist(err) {
		return status, err
	}
	if status.Status == "" {
		status.Status = "none"
	}
	return status, nil
}

func (r RestoreResult) cleanup() {
	for _, path := range r.targets() {
		_ = os.Remove(path + ".old-" + r.ID)
	}
	_ = os.RemoveAll(r.DatabasePath + ".restore")
}

// Only bootstrap runs this in a service process. initialize opens the new DB
// and runs migrations, closeDB releases it if committing the restore fails.
func ApplyPendingRestore(paths BackupPaths, initialize func() error, closeDB func()) error {
	return applyRestore(paths, initialize, closeDB, publishFile)
}

func applyRestore(paths BackupPaths, initialize func() error, closeDB func(), publishConfig func(string, []byte) error) error {
	db := paths.DatabasePath
	r, err := pendingRequest(db)
	if os.IsNotExist(err) {
		if initialize != nil {
			return initialize()
		}
		return err
	}
	if err != nil {
		return err
	}
	// The status file is the commit record. A crash after the commit only
	// requires cleanup; never roll back changes already accepted by the panel.
	var last restoreStatus
	if err := readJSON(db+".restore-status.json", &last); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot read restore commit record: %w", err)
	}
	if last.ID == r.ID {
		if last.Status != "succeeded" && last.Status != "failed" {
			return errors.New("invalid restore commit record")
		}
		if err := syncDir(filepath.Dir(db)); err != nil {
			return err
		}
		r.cleanup()
		if initialize != nil {
			return initialize()
		}
		return nil
	}
	j := restoreJournal{restoreStatus: restoreStatus{ID: r.ID}}
	journal := filepath.Join(db+".restore", "journal.json")
	err = readJSON(journal, &j)
	switching := false
	switch {
	case os.IsNotExist(err):
		if err = r.prepare(paths, &j); err == nil {
			switching = true
			err = r.switchFiles(j, publishConfig)
		}
	case err != nil:
		return fmt.Errorf("cannot read restore journal: %w", err)
	default:
		if j.ID != r.ID || (r.MihomoConfigPath != "" && r.MihomoConfigPath != paths.MihomoConfig) {
			return errors.New("restore journal does not match the installation")
		}
		switching = true
		err = errors.New("interrupted restore")
	}
	opened := false
	if err == nil && initialize != nil {
		err = initialize()
		opened = err == nil
	}
	if err == nil {
		j.Status = "succeeded"
		err = writeJSON(db+".restore-status.json", j.restoreStatus)
		if errors.Is(err, errPublished) {
			// A visible commit and a rollback must never coexist. Leave the
			// journal and old files intact until startup can sync the record.
			if opened {
				closeDB()
			}
			return err
		}
	}
	if err != nil {
		if opened {
			closeDB()
		}
		if switching {
			if rollbackErr := r.rollback(j); rollbackErr != nil {
				return fmt.Errorf("restore failed (%v), cannot recover previous files: %w", err, rollbackErr)
			}
		}
		j.Status = "failed"
		j.Error = err.Error()
		if e := writeJSON(db+".restore-status.json", j.restoreStatus); e != nil {
			log.Printf("cannot write restore status: %v", e)
		}
	}
	r.cleanup()
	log.Printf("restore %s: %s, backup=%s, error=%v", r.ID, j.Status, j.Backup, err)
	if err != nil && initialize != nil {
		// Start the original panel after an interrupted or failed restore.
		return initialize()
	}
	return err
}
