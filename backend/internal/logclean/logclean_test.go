package logclean

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/panellog"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fakeCore struct {
	mu    sync.Mutex
	lines []string
}

func (f *fakeCore) ClearLogs() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.lines)
	f.lines = nil
	return n
}

func (f *fakeCore) DropLogsBefore(cutoff time.Time) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.lines[:0]
	removed := 0
	for _, l := range f.lines {
		ts, err := time.Parse(time.RFC3339, strings.SplitN(l, " ", 2)[0])
		if err == nil && ts.Before(cutoff) {
			removed++
			continue
		}
		kept = append(kept, l)
	}
	f.lines = kept
	return removed
}

func (f *fakeCore) LogCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.lines)
}

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.PanelSetting{}, &models.TrafficRecord{}, &models.ProxyUser{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func resetPanel() { panellog.Clear() }

func TestSettingsDefaultsAndValidation(t *testing.T) {
	db := openDB(t)
	if s := LoadSettings(db); s.RetentionDays != 7 || s.MaxSizeMB != 10 {
		t.Fatalf("defaults = %+v", s)
	}
	if err := SaveSettings(db, Settings{RetentionDays: 3, MaxSizeMB: 2}); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(db); s.RetentionDays != 3 || s.MaxSizeMB != 2 {
		t.Fatalf("saved = %+v", s)
	}
	if err := SaveSettings(db, Settings{RetentionDays: 0, MaxSizeMB: 0}); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(db); s.RetentionDays != 0 || s.MaxSizeMB != 0 {
		t.Fatalf("zero = %+v", s)
	}
	if err := SaveSettings(db, Settings{RetentionDays: -1, MaxSizeMB: 1}); err == nil {
		t.Fatal("negative retention accepted")
	}
	db.Model(&models.PanelSetting{}).Where("key = ?", RetentionDaysKey).Update("value", "abc")
	if s := LoadSettings(db); s.RetentionDays != 7 {
		t.Fatalf("invalid value should fall back to default, got %+v", s)
	}
}

func TestClearEmptiesBuffersAndTruncatesOpenFile(t *testing.T) {
	resetPanel()
	dir := t.TempDir()
	path := filepath.Join(dir, "3m-ui.log")
	// Writer that keeps the file open in append mode, like supervise-daemon.
	w, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	fmt.Fprintln(w, "2027/01/01 00:00:00 old line")
	panellog.Append("panel line 1")
	panellog.Append("panel line 2")
	core := &fakeCore{lines: []string{"2027-01-01T00:00:00Z a", "2027-01-01T00:00:01Z b"}}
	m := New(openDB(t), core, dir, []string{path, filepath.Join(dir, "missing.log")})

	res := m.Clear("test")
	if res.PanelLines != 2 || res.CoreLines != 2 {
		t.Fatalf("cleared counts = %+v", res)
	}
	if len(res.Files) != 1 || res.Files[0].Action != "cleared" || res.Files[0].SizeAfter != 0 {
		t.Fatalf("files = %+v", res.Files)
	}
	if n := len(panellog.Lines()); n != 0 {
		t.Fatalf("panel buffer still has %d lines", n)
	}
	if core.LogCount() != 0 {
		t.Fatal("core buffer not cleared")
	}
	// The still-open writer must append at the start, not leave a hole.
	fmt.Fprintln(w, "after clear")
	data, _ := os.ReadFile(path)
	if string(data) != "after clear\n" {
		t.Fatalf("file after clear = %q", data)
	}
}

func TestClearDoesNotFollowSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "important")
	if err := os.WriteFile(target, []byte("keep me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "3m-ui.log")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	m := New(openDB(t), nil, dir, []string{link})
	res := m.Clear("test")
	if len(res.Files) != 1 || res.Files[0].Action != "error" {
		t.Fatalf("symlink should be refused: %+v", res.Files)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "keep me\n" {
		t.Fatalf("symlink target modified: %q", data)
	}
}

func TestRetentionByAgeAndSize(t *testing.T) {
	resetPanel()
	dir := t.TempDir()
	path := filepath.Join(dir, "3m-ui.log")
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.Local)
	old := now.Add(-10 * 24 * time.Hour).Format("2006/01/02 15:04:05")
	recent := now.Add(-1 * time.Hour).Format("2006/01/02 15:04:05")
	content := old + " old one\n  continuation of old\n" + recent + " fresh one\n" + recent + " fresh two\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	panellog.Append(now.Add(-30*24*time.Hour).Format(time.RFC3339) + " [panel] ancient")
	panellog.Append(now.Add(-time.Hour).Format(time.RFC3339) + " [panel] recent")
	core := &fakeCore{lines: []string{
		now.Add(-30 * 24 * time.Hour).Format(time.RFC3339) + " ancient",
		now.Format(time.RFC3339) + " fresh",
	}}
	db := openDB(t)
	if err := SaveSettings(db, Settings{RetentionDays: 7, MaxSizeMB: 0}); err != nil {
		t.Fatal(err)
	}
	m := New(db, core, dir, []string{path})
	res := m.ApplyRetention(now)
	if res.PanelLines != 1 || res.CoreLines != 1 {
		t.Fatalf("age retention counts = %+v", res)
	}
	data, _ := os.ReadFile(path)
	want := recent + " fresh one\n" + recent + " fresh two\n"
	if string(data) != want {
		t.Fatalf("file after age retention = %q, want %q", data, want)
	}

	// Size limit: 1 MiB, file grows beyond it -> trimmed to about half.
	if err := SaveSettings(db, Settings{RetentionDays: 0, MaxSizeMB: 1}); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := 0; b.Len() < 3<<20; i++ {
		fmt.Fprintf(&b, "%s line %06d %s\n", recent, i, strings.Repeat("x", 80))
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	lastLine := b.String()[strings.LastIndex(strings.TrimSuffix(b.String(), "\n"), "\n")+1:]
	res = m.ApplyRetention(now)
	data, _ = os.ReadFile(path)
	if len(data) > 1<<20 || len(data) < 1<<18 {
		t.Fatalf("size after trim = %d", len(data))
	}
	if !strings.HasSuffix(string(data), lastLine) {
		t.Fatal("trim did not keep the newest lines")
	}
	if data[0] < '0' || data[0] > '9' {
		t.Fatalf("trim did not start at a line boundary: %q", data[:20])
	}
	if len(res.Files) != 1 || res.Files[0].Action != "trimmed" {
		t.Fatalf("files = %+v", res.Files)
	}
}

func TestRetentionDisabledKeepsEverything(t *testing.T) {
	resetPanel()
	dir := t.TempDir()
	path := filepath.Join(dir, "3m-ui.log")
	content := "2000/01/01 00:00:00 very old\n"
	_ = os.WriteFile(path, []byte(content), 0o600)
	db := openDB(t)
	_ = SaveSettings(db, Settings{RetentionDays: 0, MaxSizeMB: 0})
	m := New(db, nil, dir, []string{path})
	panellog.Append("2000-01-01T00:00:00Z [panel] old")
	m.ApplyRetention(time.Now())
	data, _ := os.ReadFile(path)
	if string(data) != content || len(panellog.Lines()) != 1 {
		t.Fatalf("disabled retention removed data: %q", data)
	}
}

func TestClearLeavesDatabaseDataAlone(t *testing.T) {
	db := openDB(t)
	db.Create(&models.ProxyUser{Username: "u1"})
	db.Create(&models.TrafficRecord{ProxyUserID: 1, UploadBytes: 10, DownloadBytes: 20})
	var before struct{ U, T int64 }
	db.Model(&models.ProxyUser{}).Count(&before.U)
	db.Model(&models.TrafficRecord{}).Count(&before.T)
	m := New(db, nil, t.TempDir(), nil)
	m.Clear("test")
	m.ApplyRetention(time.Now())
	var after struct{ U, T int64 }
	db.Model(&models.ProxyUser{}).Count(&after.U)
	db.Model(&models.TrafficRecord{}).Count(&after.T)
	if before != after || after.U != 1 || after.T != 1 {
		t.Fatalf("database rows changed: before=%+v after=%+v", before, after)
	}
}

func TestMenuRequestFileClearsLogs(t *testing.T) {
	resetPanel()
	dir := t.TempDir()
	panellog.Append("hello")
	m := New(openDB(t), &fakeCore{}, dir, nil)
	if err := os.WriteFile(filepath.Join(dir, RequestFileName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.handleRequest()
	if _, err := os.Stat(filepath.Join(dir, RequestFileName)); !os.IsNotExist(err) {
		t.Fatal("request file not consumed")
	}
	raw, err := os.ReadFile(filepath.Join(dir, ResultFileName))
	if err != nil || !strings.Contains(string(raw), "ssh-menu") {
		t.Fatalf("result = %q err=%v", raw, err)
	}
	if len(panellog.Lines()) != 0 {
		t.Fatal("panel logs not cleared by request")
	}
}

func TestConcurrentClearAndAppend(t *testing.T) {
	resetPanel()
	dir := t.TempDir()
	path := filepath.Join(dir, "3m-ui.log")
	w, _ := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	defer w.Close()
	m := New(openDB(t), &fakeCore{}, dir, []string{path})
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				panellog.Append("line")
				fmt.Fprintln(w, "2027/01/01 00:00:00 file line")
				_ = panellog.Lines()
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			m.Clear("race")
			m.ApplyRetention(time.Now())
			_ = m.Status()
		}
		close(stop)
	}()
	wg.Wait()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// No sparse hole: allocated blocks must cover the size.
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Blocks*512 < info.Size() {
		t.Fatalf("file has a hole: size=%d blocks=%d", info.Size(), st.Blocks)
	}
}
