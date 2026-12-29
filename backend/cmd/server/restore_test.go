//go:build linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/bootstrap"
)

// Run the actual inspection subcommands from a temporary install. Only the
// init system, root check and network health check are simulated.
func TestOfflineRecoveryCommand(t *testing.T) {
	cmd := os.Getenv("_TEST_RECOVERY_CMD")
	switch cmd {
	case "verify-restore", "storage-paths":
		os.Args = []string{"3m-ui-bin", cmd}
		main()
	}
}

func TestOfflineRecovery(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "host")
	data := filepath.Join(root, "var/lib/3m-ui")
	configPath := filepath.Join(root, "etc/3m-ui/config.yaml")
	bin := filepath.Join(root, "usr/local/lib/3m-ui")
	entry := filepath.Join(root, "usr/local/bin/3m-ui")
	tools := filepath.Join(dir, "tools")
	write := func(path string, content []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0700); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write(filepath.Join(root, "run/systemd/system/test"), nil)
	write(filepath.Join(root, "etc/systemd/system/3m-ui.service"), []byte("[Service]\n"))
	write(filepath.Join(tools, "id"), []byte("#!/bin/sh\necho 0\n"))
	write(filepath.Join(tools, "systemctl"), []byte("#!/bin/sh\nexit 0\n"))
	write(entry, read("../../../scripts/3m-ui"))
	write(filepath.Join(bin, "install.sh"), read("../../../scripts/install.sh"))
	write(filepath.Join(bin, "3m-ui-bin"), []byte(`#!/bin/sh
case "$1" in
    healthcheck) exit 0;;
    storage-paths|verify-restore)
        _TEST_RECOVERY_CMD="$1" "$_TEST_RECOVERY_BIN" -test.run '^TestOfflineRecoveryCommand$' > "$THREE_M_UI_ROOT/output" || exit 1
        sed '/^PASS$/d' "$THREE_M_UI_ROOT/output"
        ;;
    *) exit 1;;
esac
`))
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("_TEST_RECOVERY_BIN", executable)
	t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
	t.Setenv("THREE_M_UI_ROOT", root)
	t.Setenv("THREE_M_UI_DATA_DIR", data)
	t.Setenv("3M_UI_CERT_DIR", "")
	t.Setenv("3M_UI_DATA", "")
	first, err := bootstrap.Initialize(configPath)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := first.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	db := first.Config.Database.Path
	good := read(db)
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(entry, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("3m-ui %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("backup")
	backups := func() []string {
		files, err := filepath.Glob(filepath.Join(data, "backups", "*.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	if len(backups()) != 1 {
		t.Fatal("missing native backup")
	}
	snap := backups()[0]
	for i, state := range []string{"missing", "corrupt"} {
		if state == "missing" {
			if err := os.Remove(db); err != nil {
				t.Fatal(err)
			}
		} else {
			write(db, []byte("damaged"))
		}
		out := run("restore", snap, "--offline", "--yes")
		if !strings.Contains(out, "Snapshot restored") || !bytes.Equal(read(db), good) {
			t.Fatalf("%s DB not restored: %s", state, out)
		}
		if len(backups()) != i+2 {
			t.Fatalf("%s: rescue copy not retained", state)
		}
	}

	// A complete-looking snapshot without the actual database must not
	// succeed by allowing bootstrap to create a new administrator and DB.
	unpacked := filepath.Join(dir, "unpacked")
	if err := os.Mkdir(unpacked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("tar", "-xzf", snap, "-C", unpacked).Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(unpacked, "data", filepath.Base(db))); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(dir, "incomplete.tar.gz")
	if err := exec.Command("tar", "-czf", invalid, "-C", unpacked, ".").Run(); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{nil, {"--offline"}} {
		args := append([]string{"restore", invalid, "--yes"}, flags...)
		if err := exec.Command(entry, args...).Run(); err == nil {
			t.Fatal("invalid snapshot accepted")
		}
		if !bytes.Equal(read(db), good) || len(backups()) != 3 {
			t.Fatal("bad snapshot reached the cutover")
		}
	}

	// The init system may return an error even though a replacement
	// process has already opened SQLite. If the subsequent stop fails,
	// leave its files untouched and report the rescue archive.
	write(filepath.Join(tools, "systemctl"), []byte(`#!/bin/sh
case "$1" in
    start) echo active > "$THREE_M_UI_DATA_DIR/active"; exit 1;;
    stop) [ ! -f "$THREE_M_UI_DATA_DIR/active" ] || exit 1;;
esac
exit 0
`))
	write(db, []byte("damaged"))
	out, err := exec.Command(entry, "restore", snap, "--offline", "--yes").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Could not stop the service safely") {
		t.Fatalf("expected failed stop during rollback: %v\n%s", err, out)
	}
	if !bytes.Equal(read(db), good) || string(read(filepath.Join(data, "active"))) != "active\n" || len(backups()) != 4 {
		t.Fatal("rollback replaced active files or lost the rescue snapshot")
	}
}
