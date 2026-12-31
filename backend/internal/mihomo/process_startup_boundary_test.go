package mihomo

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestStartReportsExitRecordedAtStartupProbeDeadline(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mihomo")
	config := filepath.Join(dir, "config.yaml")
	buildSleeperBinary(t, binary)
	if err := os.WriteFile(config, []byte("mixed-port: 0"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(AllowBinaryPathPrefixForTesting(dir))

	for i := 0; i < 3; i++ {
		pm := NewProcessManager(binary, config)
		res := make(chan error, 1)
		go func() { res <- pm.Start() }()

		var pid int
		var done chan struct{}
		var started time.Time
		deadline := time.Now().Add(2 * time.Second)
		for pid == 0 && time.Now().Before(deadline) {
			pm.mu.Lock()
			pid, done, started = pm.pid, pm.done, pm.startTime
			pm.mu.Unlock()
			if pid == 0 {
				time.Sleep(time.Millisecond)
			}
		}
		if pid == 0 {
			t.Fatal("core did not start")
		}

		// Hold the state lock while the core dies across the 500ms probe
		// deadline, forcing the timer branch to win before the exit is recorded.
		time.Sleep(time.Until(started.Add(400 * time.Millisecond)))
		pm.mu.Lock()
		_ = syscall.Kill(pid, syscall.SIGKILL)
		time.Sleep(time.Until(started.Add(600 * time.Millisecond)))
		pm.mu.Unlock()

		var err error
		select {
		case err = <-res:
		case <-time.After(3 * time.Second):
			t.Fatal("Start did not return")
		}
		<-done
		pm.mu.Lock()
		desired := pm.desired
		pm.mu.Unlock()
		_ = pm.quiesce()
		if err == nil {
			t.Fatalf("iteration %d: Start returned success for a core that exited during the startup probe (desired=%v)", i, desired)
		}
		if desired {
			t.Fatalf("iteration %d: desired remains true after failed startup", i)
		}
	}
}
