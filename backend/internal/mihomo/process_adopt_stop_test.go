package mihomo

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStopAdoptedCoreAfterBinaryRemoved(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mihomo")
	config := filepath.Join(dir, "config.yaml")
	buildSleeperBinary(t, binary)
	if err := os.WriteFile(config, []byte("mixed-port: 0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(AllowBinaryPathPrefixForTesting(dir))

	cmd := exec.Command(binary, "-d", dir, "-f", config)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	deadline := time.Now().Add(2 * time.Second)
	for !processAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}

	pm := NewProcessManager(binary, config)
	if err := pm.Start(); err != nil {
		t.Fatalf("adopt: %v", err)
	}
	status, err := pm.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.PID != pid {
		t.Fatalf("adopted pid %d, want external pid %d", status.PID, pid)
	}
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	if pm.matchesMihomoExe(pid) {
		// The stop path must still finish even when the configured binary path
		// can no longer be resolved.
		t.Log("binary removal still matched; stop must remain bounded")
	}

	done := make(chan error, 1)
	go func() { done <- pm.Stop() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("stop adopted core: %v", err)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("Stop deadlocked after adopting an external Mihomo PID")
	}
	if processAlive(pid) {
		t.Fatalf("adopted pid %d still running after Stop", pid)
	}
}
