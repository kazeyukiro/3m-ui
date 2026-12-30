package mihomo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func buildSleeperBinary(t *testing.T, path string) {
	t.Helper()
	src := path + ".go"
	program := `package main
import (
	"fmt"
	"os"
	"time"
)
func main() {
	if len(os.Args) > 1 && os.Args[1] == "-v" {
		fmt.Println("Mihomo Meta v0.0.0 orphan-test")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "-t" {
		return
	}
	time.Sleep(2 * time.Minute)
}
`
	if err := os.WriteFile(src, []byte(program), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", path, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build sleeper: %v\n%s", err, out)
	}
}

func TestFindExistingProcessesSeesReplacedBinary(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mihomo")
	config := filepath.Join(dir, "config.yaml")
	buildSleeperBinary(t, binary)
	if err := os.WriteFile(config, []byte("mixed-port: 0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(AllowBinaryPathPrefixForTesting(dir))

	pm := NewProcessManager(binary, config)
	if err := pm.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = pm.Stop() })
	started, err := pm.Status()
	if err != nil {
		t.Fatal(err)
	}
	pid := started.PID
	if pid <= 0 {
		t.Fatal("expected a running pid")
	}

	replacement := binary + ".new"
	buildSleeperBinary(t, replacement)
	if err := os.Rename(replacement, binary); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(exe, " (deleted)") {
		t.Fatalf("expected replaced binary to show as deleted, exe=%q", exe)
	}

	next := NewProcessManager(binary, config)
	found := next.findExistingProcesses()
	if len(found) != 1 || found[0] != pid {
		t.Fatalf("findExistingProcesses = %v, want [%d]", found, pid)
	}
	if !next.matchesMihomoExe(pid) {
		t.Fatal("replaced binary must still be recognized so the orphan can be stopped")
	}
	if err := next.Restart(); err != nil {
		t.Fatalf("restart after binary replace: %v", err)
	}
	t.Cleanup(func() { _ = next.Stop() })
	if processAlive(pid) {
		t.Fatalf("orphan pid %d still running after restart", pid)
	}
	status, err := next.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Running || status.PID == pid {
		t.Fatalf("expected a new core process, status=%+v old=%d", status, pid)
	}
	time.Sleep(50 * time.Millisecond)
}
