package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/acme"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
)

func writeTestConfig(t *testing.T, dir, dbPath string) string {
	t.Helper()
	cfgPath := filepath.Join(dir, "config.yaml")
	body := `server:
  port: 8080
  listen: ""
database:
  path: ` + dbPath + `
jwt:
  secret: "test-secret-32-bytes-long-enough-aaa!!"
security:
  credential_key: "test-credential-key-32-bytes-long-aaa!!"
`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

func TestWritePanelInfoReportsEnabledSSLListeners(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "3m-ui.db")
	cfgPath := writeTestConfig(t, dir, dbPath)

	db, err := database.InitDB(dbPath)
	if err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}
	if err := acme.SaveSettings(db, acme.Settings{
		Enabled:    true,
		Domain:     "panel.example.com",
		ListenHTTP: ":18080",
		ListenTLS:  ":18443",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	var buf bytes.Buffer
	if err := writePanelInfo(&buf, cfgPath); err != nil {
		t.Fatalf("writePanelInfo: %v", err)
	}
	got := buf.String()
	for _, want := range []string{
		"port=8080\n",
		"ssl_enabled=true\n",
		"listen_http=:18080\n",
		"listen_tls=:18443\n",
		"domain=panel.example.com\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
}

func TestWritePanelInfoDefaultsToSSLDisabled(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeTestConfig(t, dir, filepath.Join(dir, "missing.db"))

	var buf bytes.Buffer
	if err := writePanelInfo(&buf, cfgPath); err != nil {
		t.Fatalf("writePanelInfo: %v", err)
	}
	got := buf.String()
	if !strings.Contains(got, "ssl_enabled=false\n") || !strings.Contains(got, "port=8080\n") {
		t.Errorf("unexpected output:\n%s", got)
	}
}
