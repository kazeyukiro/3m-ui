package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestControllerSecretStableAcrossPanelRestart(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	committed := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := os.WriteFile(cfgPath, []byte("secret: "+committed+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	InitControllerSecret(cfgPath)
	if got := ControllerSecret(); got != committed {
		t.Fatalf("controller secret = %q, want committed %q", got, committed)
	}
	if got := GetDefaultTemplate().Secret; got != committed {
		t.Fatalf("template secret = %q, want %q", got, committed)
	}
	persisted, err := os.ReadFile(filepath.Join(dir, controllerSecretFileName))
	if err != nil || string(persisted) != committed+"\n" {
		t.Fatalf("companion secret = %q, err=%v", persisted, err)
	}

	// A panel restart may find the previous core still serving config.yaml.
	// Loading the committed secret must not rotate it underneath the core.
	controllerSecretMu.Lock()
	controllerSecretValue = ""
	controllerSecretMu.Unlock()
	InitControllerSecret(cfgPath)
	if got := ControllerSecret(); got != committed {
		t.Fatalf("secret rotated across restart: %q, want %q", got, committed)
	}
}

func TestControllerSecretPersistedAndAlignedOnRollback(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("listeners: []\n"), 0600); err != nil {
		t.Fatal(err)
	}

	InitControllerSecret(cfgPath)
	generated := ControllerSecret()
	if len(generated) != 32 {
		t.Fatalf("generated secret length = %d, want 32", len(generated))
	}
	controllerSecretMu.Lock()
	controllerSecretValue = ""
	controllerSecretMu.Unlock()
	InitControllerSecret(cfgPath)
	if got := ControllerSecret(); got != generated {
		t.Fatalf("secret not restored from companion file: %q, want %q", got, generated)
	}
	if got := GetDefaultTemplate().Secret; got != generated {
		t.Fatalf("template secret after restart = %q, want %q", got, generated)
	}

	previous := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	SyncControllerSecretFromConfig("secret: " + previous + "\nlisteners: []\n")
	if got := ControllerSecret(); got != previous {
		t.Fatalf("rollback secret = %q, want %q", got, previous)
	}
	if got := GetDefaultTemplate().Secret; got != previous {
		t.Fatalf("template secret after rollback = %q, want %q", got, previous)
	}
}
