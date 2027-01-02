// Package logclean clears and retains the panel's logs:
//   - the in-memory panel log ring shown on the Logs page,
//   - the in-memory Mihomo core log ring,
//   - the service log file written by OpenRC (output_log/error_log), when present.
//
// Traffic history, users, listeners and every other database table are never
// touched here. Under systemd the panel's stderr goes to journald, which the
// panel does not manage; journald applies its own limits.

package logclean

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/panellog"
	"gorm.io/gorm"
)

const (
	// RetentionDaysKey stores the age limit in days. 0 disables age-based cleanup.
	RetentionDaysKey = "log_retention_days"
	// MaxSizeMBKey stores the service log file size limit in MiB. 0 disables it.
	MaxSizeMBKey = "log_max_size_mb"

	DefaultRetentionDays = 7
	DefaultMaxSizeMB     = 10

	maxRetentionDays = 3650
	maxSizeMB        = 10240

	// RequestFileName is created in the data directory by the SSH menu
	// ("clear logs"). The running panel picks it up, clears its logs and
	// writes the result to ResultFileName.
	RequestFileName = "clear-logs.request"
	ResultFileName  = "clear-logs.result"

	checkInterval     = 5 * time.Second
	retentionInterval = time.Minute
)

// CoreLogs is the Mihomo in-memory log buffer.
type CoreLogs interface {
	ClearLogs() int
	DropLogsBefore(cutoff time.Time) int
	LogCount() int
}

// Settings is the persisted automatic cleanup policy.
type Settings struct {
	RetentionDays int `json:"retention_days"`
	MaxSizeMB     int `json:"max_size_mb"`
}

// FileResult describes one service log file.
type FileResult struct {
	Path       string `json:"path"`
	SizeBefore int64  `json:"size_before"`
	SizeAfter  int64  `json:"size_after"`
	Action     string `json:"action"` // cleared, trimmed, unchanged, error
	Error      string `json:"error,omitempty"`
}

// Result is returned by manual and automatic cleanup.
type Result struct {
	PanelLines int          `json:"panel_lines"`
	CoreLines  int          `json:"core_lines"`
	Files      []FileResult `json:"files"`
	FreedBytes int64        `json:"freed_bytes"`
	Trigger    string       `json:"trigger,omitempty"`
	Time       time.Time    `json:"time"`
}

// File is a service log file as currently present on disk.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Status is returned by GET /system/logs/cleanup.
type Status struct {
	Settings
	Defaults   Settings `json:"defaults"`
	PanelLines int      `json:"panel_lines"`
	CoreLines  int      `json:"core_lines"`
	Files      []File   `json:"files"`
}

// Manager owns the cleanup policy and the background loop.
type Manager struct {
	db      *gorm.DB
	core    CoreLogs
	dataDir string
	files   []string

	opMu sync.Mutex // serializes clear/retention file rewrites

	stopOnce sync.Once
	stop     chan struct{}
	done     chan struct{}
	started  bool
	startMu  sync.Mutex
}

// New creates a manager. dataDir holds the request/result files; logFiles are
// candidate service log files (missing ones are ignored).
func New(db *gorm.DB, core CoreLogs, dataDir string, logFiles []string) *Manager {
	return &Manager{db: db, core: core, dataDir: dataDir, files: logFiles, stop: make(chan struct{}), done: make(chan struct{})}
}

// DefaultLogFiles returns the service log file locations used by the
// installer: OpenRC writes /var/log/3m-ui/3m-ui.log; older builds used
// <data>/logs/3m-ui.log. THREE_M_UI_LOG_FILE overrides the list.
func DefaultLogFiles(dataDir string) []string {
	if v := strings.TrimSpace(os.Getenv("THREE_M_UI_LOG_FILE")); v != "" {
		return []string{v}
	}
	out := []string{"/var/log/3m-ui/3m-ui.log"}
	if dataDir != "" {
		out = append(out, filepath.Join(dataDir, "logs", "3m-ui.log"))
	}
	return out
}

func readIntSetting(db *gorm.DB, key string, def, max int) int {
	if db == nil {
		return def
	}
	var row models.PanelSetting
	if err := db.Where("key = ?", key).First(&row).Error; err != nil {
		return def
	}
	raw := strings.TrimSpace(row.Value)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return def
	}
	if n > max {
		n = max
	}
	return n
}

// LoadSettings returns the policy, falling back to defaults for missing or
// invalid values.
func LoadSettings(db *gorm.DB) Settings {
	return Settings{
		RetentionDays: readIntSetting(db, RetentionDaysKey, DefaultRetentionDays, maxRetentionDays),
		MaxSizeMB:     readIntSetting(db, MaxSizeMBKey, DefaultMaxSizeMB, maxSizeMB),
	}
}

// SaveSettings validates and stores the policy.
func SaveSettings(db *gorm.DB, s Settings) error {
	if db == nil {
		return errors.New("database is not configured")
	}
	if s.RetentionDays < 0 || s.RetentionDays > maxRetentionDays {
		return fmt.Errorf("retention_days must be between 0 and %d", maxRetentionDays)
	}
	if s.MaxSizeMB < 0 || s.MaxSizeMB > maxSizeMB {
		return fmt.Errorf("max_size_mb must be between 0 and %d", maxSizeMB)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for k, v := range map[string]int{RetentionDaysKey: s.RetentionDays, MaxSizeMBKey: s.MaxSizeMB} {
			var row models.PanelSetting
			err := tx.Where("key = ?", k).First(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if err := tx.Create(&models.PanelSetting{Key: k, Value: strconv.Itoa(v)}).Error; err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			row.Value = strconv.Itoa(v)
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// openLogFile opens a regular log file for rewriting without following a
// symlink, so a planted link cannot redirect truncation to another file.
func openLogFile(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fmt.Errorf("%s is not a regular file", path)
	}
	return f, info, nil
}

// rewriteInPlace replaces the content of an open file. The file is truncated
// and rewritten through the same inode, so a writer that holds it open with
// O_APPEND (OpenRC supervise-daemon) keeps appending after the new end.
func rewriteInPlace(f *os.File, content []byte) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	if len(content) == 0 {
		return nil
	}
	_, err := f.WriteAt(content, 0)
	return err
}

// Clear empties every log store.
func (m *Manager) Clear(trigger string) Result {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	res := Result{Trigger: trigger, Time: time.Now(), Files: []FileResult{}}
	res.PanelLines = panellog.Clear()
	if m.core != nil {
		res.CoreLines = m.core.ClearLogs()
	}
	for _, path := range m.files {
		fr, ok := clearFile(path)
		if !ok {
			continue
		}
		res.Files = append(res.Files, fr)
		if fr.Error == "" && fr.SizeBefore > fr.SizeAfter {
			res.FreedBytes += fr.SizeBefore - fr.SizeAfter
		}
	}
	log.Printf("logs: cleared (%s): panel=%d mihomo=%d files=%d freed=%d bytes", trigger, res.PanelLines, res.CoreLines, len(res.Files), res.FreedBytes)
	return res
}

func clearFile(path string) (FileResult, bool) {
	fr := FileResult{Path: path}
	f, info, err := openLogFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fr, false
		}
		fr.Action = "error"
		fr.Error = err.Error()
		return fr, true
	}
	defer f.Close()
	fr.SizeBefore = info.Size()
	if err := f.Truncate(0); err != nil {
		fr.Action = "error"
		fr.Error = err.Error()
		fr.SizeAfter = fr.SizeBefore
		return fr, true
	}
	fr.Action = "cleared"
	return fr, true
}

// logLineTime parses the timestamp prefixes the panel (stdlib log:
// "2006/01/02 15:04:05") and RFC3339 writers put at the start of a line.
func logLineTime(line []byte) (time.Time, bool) {
	s := string(line)
	if len(s) >= 19 && s[4] == '/' && s[7] == '/' {
		if ts, err := time.ParseInLocation("2006/01/02 15:04:05", s[:19], time.Local); err == nil {
			return ts, true
		}
	}
	if idx := strings.IndexByte(s, ' '); idx >= 20 {
		if ts, err := time.Parse(time.RFC3339, s[:idx]); err == nil {
			return ts, true
		}
	}
	return time.Time{}, false
}

// ApplyRetention enforces the age and size limits once.
func (m *Manager) ApplyRetention(now time.Time) Result {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	s := LoadSettings(m.db)
	res := Result{Trigger: "retention", Time: now, Files: []FileResult{}}
	var cutoff time.Time
	if s.RetentionDays > 0 {
		cutoff = now.Add(-time.Duration(s.RetentionDays) * 24 * time.Hour)
		res.PanelLines = panellog.DropBefore(cutoff)
		if m.core != nil {
			res.CoreLines = m.core.DropLogsBefore(cutoff)
		}
	}
	var maxBytes int64
	if s.MaxSizeMB > 0 {
		maxBytes = int64(s.MaxSizeMB) << 20
	}
	if cutoff.IsZero() && maxBytes == 0 {
		return res
	}
	for _, path := range m.files {
		fr, ok := retainFile(path, cutoff, maxBytes)
		if !ok {
			continue
		}
		res.Files = append(res.Files, fr)
		if fr.Error == "" && fr.SizeBefore > fr.SizeAfter {
			res.FreedBytes += fr.SizeBefore - fr.SizeAfter
		}
	}
	if res.PanelLines > 0 || res.CoreLines > 0 || res.FreedBytes > 0 {
		log.Printf("logs: retention removed panel=%d mihomo=%d freed=%d bytes", res.PanelLines, res.CoreLines, res.FreedBytes)
	}
	return res
}

func retainFile(path string, cutoff time.Time, maxBytes int64) (FileResult, bool) {
	fr := FileResult{Path: path, Action: "unchanged"}
	f, info, err := openLogFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fr, false
		}
		fr.Action = "error"
		fr.Error = err.Error()
		return fr, true
	}
	defer f.Close()
	fr.SizeBefore = info.Size()
	fr.SizeAfter = info.Size()
	overSize := maxBytes > 0 && info.Size() > maxBytes
	if cutoff.IsZero() && !overSize {
		return fr, true
	}

	start := int64(0)
	if !cutoff.IsZero() {
		off, err := firstFreshOffset(f, info.Size(), cutoff)
		if err != nil {
			fr.Action = "error"
			fr.Error = err.Error()
			return fr, true
		}
		start = off
	}
	if maxBytes > 0 && info.Size()-start > maxBytes {
		// Keep the newest half of the limit so the file is not rewritten on
		// every check while the service keeps logging.
		keep := maxBytes / 2
		if keep < 1 {
			keep = 1
		}
		cand := info.Size() - keep
		if cand > start {
			aligned, err := nextLineStart(f, cand, info.Size())
			if err != nil {
				fr.Action = "error"
				fr.Error = err.Error()
				return fr, true
			}
			start = aligned
		}
	}
	if start <= 0 {
		return fr, true
	}
	tail := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(tail, start); err != nil && !errors.Is(err, io.EOF) {
		fr.Action = "error"
		fr.Error = err.Error()
		return fr, true
	}
	if err := rewriteInPlace(f, tail); err != nil {
		fr.Action = "error"
		fr.Error = err.Error()
		return fr, true
	}
	fr.SizeAfter = int64(len(tail))
	fr.Action = "trimmed"
	return fr, true
}

// firstFreshOffset returns the offset of the first line that is not older
// than cutoff. Lines without a timestamp inherit the previous line's age.
func firstFreshOffset(f *os.File, size int64, cutoff time.Time) (int64, error) {
	r := bufio.NewReaderSize(io.NewSectionReader(f, 0, size), 64*1024)
	var off int64
	dropping := false
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			if ts, ok := logLineTime(line); ok {
				dropping = ts.Before(cutoff)
			}
			if !dropping {
				return off, nil
			}
			off += int64(len(line))
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return off, nil
			}
			return 0, err
		}
	}
}

// nextLineStart returns the offset of the first line that starts at or after off.
func nextLineStart(f *os.File, off, size int64) (int64, error) {
	if off <= 0 {
		return 0, nil
	}
	buf := make([]byte, size-off)
	if _, err := f.ReadAt(buf, off); err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	prev := make([]byte, 1)
	if _, err := f.ReadAt(prev, off-1); err == nil && prev[0] == '\n' {
		return off, nil
	}
	if i := bytes.IndexByte(buf, '\n'); i >= 0 {
		return off + int64(i) + 1, nil
	}
	return size, nil
}

// Status reports the current policy and log sizes.
func (m *Manager) Status() Status {
	st := Status{Settings: LoadSettings(m.db), Defaults: Settings{RetentionDays: DefaultRetentionDays, MaxSizeMB: DefaultMaxSizeMB}, Files: []File{}}
	st.PanelLines = len(panellog.Lines())
	if m.core != nil {
		st.CoreLines = m.core.LogCount()
	}
	for _, path := range m.files {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		st.Files = append(st.Files, File{Path: path, Size: info.Size()})
	}
	return st
}

func (m *Manager) handleRequest() {
	if m.dataDir == "" {
		return
	}
	req := filepath.Join(m.dataDir, RequestFileName)
	if _, err := os.Lstat(req); err != nil {
		return
	}
	res := m.Clear("ssh-menu")
	_ = os.Remove(req)
	raw, _ := json.Marshal(res)
	tmp := filepath.Join(m.dataDir, ResultFileName+".tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, filepath.Join(m.dataDir, ResultFileName))
	}
}

// Start runs the background loop: it serves SSH-menu requests every few
// seconds and applies retention about once a minute.
func (m *Manager) Start() {
	m.startMu.Lock()
	if m.started {
		m.startMu.Unlock()
		return
	}
	m.started = true
	m.startMu.Unlock()
	go func() {
		defer close(m.done)
		tick := time.NewTicker(checkInterval)
		defer tick.Stop()
		var last time.Time
		for {
			select {
			case <-m.stop:
				return
			case now := <-tick.C:
				m.handleRequest()
				if last.IsZero() || now.Sub(last) >= retentionInterval {
					last = now
					m.ApplyRetention(now)
				}
			}
		}
	}()
}

// Stop ends the background loop.
func (m *Manager) Stop() {
	m.stopOnce.Do(func() { close(m.stop) })
	m.startMu.Lock()
	started := m.started
	m.startMu.Unlock()
	if started {
		<-m.done
	}
}
