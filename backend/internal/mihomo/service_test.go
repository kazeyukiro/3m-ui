package mihomo

import (
	"os"
	"path/filepath"
	"testing"

	dbconfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
)

func TestApplyConfigCreatesBackupAndRollbackRestoresPreviousConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	old := "mixed-port: 7890\n"
	candidate := "mixed-port: 7891\n"
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}

	svc := &Service{cm: NewConfigManager(path)}
	if err := svc.ApplyConfig(candidate); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != candidate {
		t.Fatalf("applied config = %q, want %q", got, candidate)
	}

	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if string(backup) != old {
		t.Fatalf("backup = %q, want %q", backup, old)
	}

	if err := svc.RollbackConfig(); err != nil {
		t.Fatalf("RollbackConfig: %v", err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != old {
		t.Fatalf("rolled back config = %q, want %q", got, old)
	}
}

func TestApplyConfigDoesNotRequireMihomoProcessManager(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("mixed-port: 7890\n"), 0600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{cm: NewConfigManager(path)}
	if err := svc.ApplyConfig("mixed-port: 7892\n"); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
}

func TestApplyValidationFailurePreservesRollbackPoint(t *testing.T) {
	dir := t.TempDir()
	p := dir + "/config.yaml"
	cm := NewConfigManager(p)
	if e := cm.SaveConfig("mode: rule\n"); e != nil {
		t.Fatal(e)
	}
	s := &Service{cm: cm}
	if e := s.ApplyConfig("mode: direct\n"); e != nil {
		t.Fatal(e)
	}
	s.pm = NewProcessManager(dir+"/unavailable", p)
	if e := s.ApplyConfig("mode: global\n"); e == nil {
		t.Fatal("expected validation failure")
	}
	got, e := os.ReadFile(p + ".bak")
	if e != nil {
		t.Fatal(e)
	}
	if string(got) != "mode: rule\n" {
		t.Errorf("failed apply replaced previous rollback point with %q", got)
	}
}
func TestReplayDoesNotReplaceRollbackPoint(t *testing.T) {
	p := t.TempDir() + "/config.yaml"
	cm := NewConfigManager(p)
	if e := cm.SaveConfig("mode: rule\n"); e != nil {
		t.Fatal(e)
	}
	s := &Service{cm: cm}
	for i := 0; i < 2; i++ {
		if e := s.ApplyConfig("mode: direct\n"); e != nil {
			t.Fatal(e)
		}
	}
	if e := s.RollbackConfig(); e != nil {
		t.Fatal(e)
	}
	got, e := cm.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	if got != "mode: rule\n" {
		t.Errorf("rollback after replay left %q", got)
	}
}

func TestBackupCommitFailureRestoresCurrentConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	svc := &Service{cm: NewConfigManager(path)}
	if err := svc.ApplyConfig("mode: rule\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".bak", 0700); err != nil {
		t.Fatal(err)
	}
	if err := svc.ApplyConfig("mode: direct\n"); err == nil {
		t.Fatal("expected backup commit failure")
	}
	if got, err := svc.cm.ReadConfig(); err != nil || got != "mode: rule\n" {
		t.Fatalf("after failed commit: %q, %v", got, err)
	}
}

func TestApplyConfigAndRollbackKeepControllerSecretAligned(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	oldSecret := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	old := "secret: " + oldSecret + "\nlisteners: []\n"
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	dbconfig.InitControllerSecret(path)
	if got := dbconfig.ControllerSecret(); got != oldSecret {
		t.Fatalf("startup did not adopt committed secret: %q", got)
	}

	svc := &Service{cm: NewConfigManager(path)}
	newSecret := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := svc.ApplyConfig("secret: " + newSecret + "\nlisteners: []\n"); err != nil {
		t.Fatal(err)
	}
	if got := dbconfig.ControllerSecret(); got != newSecret {
		t.Fatalf("applied secret not adopted: %q, want %q", got, newSecret)
	}
	if got := dbconfig.GetDefaultTemplate().Secret; got != newSecret {
		t.Fatalf("template still uses stale secret: %q", got)
	}

	if err := svc.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if got := dbconfig.ControllerSecret(); got != oldSecret {
		t.Fatalf("rollback secret not adopted: %q, want %q", got, oldSecret)
	}
	if got := dbconfig.GetDefaultTemplate().Secret; got != oldSecret {
		t.Fatalf("template still uses applied secret after rollback: %q", got)
	}
}
