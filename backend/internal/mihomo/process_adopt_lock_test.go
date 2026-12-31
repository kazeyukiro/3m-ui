package mihomo

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func writeTermIgnoringMihomo(t *testing.T, dir string) (binaryPath, configPath string) {
	t.Helper()
	binaryPath = filepath.Join(dir, "mihomo")
	configPath = filepath.Join(dir, "config.yaml")
	// Build a tiny Go binary that traps SIGTERM and sleeps 1s before exiting so
	// adopting with a duplicate exercises the duplicate-shutdown wait path.
	src := filepath.Join(dir, "main.go")
	code := `package main
import (
	"os"
	"os/signal"
	"syscall"
	"time"
)
func main() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM)
	select {
	case <-ch:
		time.Sleep(600 * time.Millisecond)
		os.Exit(0)
	case <-time.After(30 * time.Second):
	}
}
`
	if err := os.WriteFile(src, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", binaryPath, src)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build slow-term binary: %v\n%s", err, out)
	}
	if err := os.WriteFile(configPath, []byte("mixed-port: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return binaryPath, configPath
}

func TestAdoptExistingDoesNotHoldMutexWhileWaitingForDuplicates(t *testing.T) {
	dir := t.TempDir()
	binary, config := writeTermIgnoringMihomo(t, dir)
	t.Cleanup(AllowBinaryPathPrefixForTesting(dir))

	c1 := exec.Command(binary, "-d", dir, "-f", config)
	c2 := exec.Command(binary, "-d", dir, "-f", config)
	if err := c1.Start(); err != nil {
		t.Fatal(err)
	}
	if err := c2.Start(); err != nil {
		_ = c1.Process.Kill()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c1.Process.Kill()
		_ = c2.Process.Kill()
		_, _ = c1.Process.Wait()
		_, _ = c2.Process.Wait()
	})

	pm := NewProcessManager(binary, config)
	startDone := make(chan error, 1)
	go func() {
		startDone <- pm.Start()
	}()

	// Give Start() a moment to enter duplicate-termination wait.
	time.Sleep(150 * time.Millisecond)

	// IsRunning() acquires pm.mu; it must not be blocked for the 600ms+ SIGTERM wait.
	t0 := time.Now()
	_ = pm.IsRunning()
	lockWait := time.Since(t0)
	t.Logf("IsRunning() lock wait during duplicate termination = %s", lockWait.Round(time.Millisecond))

	if err := <-startDone; err != nil {
		t.Fatalf("Start() adopting with duplicate failed: %v", err)
	}
	t.Cleanup(func() { _ = pm.Stop() })

	if lockWait > 200*time.Millisecond {
		t.Fatalf("pm.mu held during duplicate-process wait: IsRunning() blocked for %s", lockWait.Round(time.Millisecond))
	}
}

func TestImmediateExitDoesNotTriggerCrashHandler(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mihomo")
	config := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("mixed-port: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(AllowBinaryPathPrefixForTesting(dir))

	pm := NewProcessManager(binary, config)
	var crashCalls atomic.Int32
	pm.SetCrashHandler(func(error) {
		crashCalls.Add(1)
	})

	for i := 0; i < 5; i++ {
		err := pm.Start()
		if err == nil {
			t.Fatalf("iter %d: expected Start to fail on immediate exit", i)
		}
	}
	time.Sleep(150 * time.Millisecond)
	if n := crashCalls.Load(); n != 0 {
		t.Fatalf("crashHandler fired %d times on immediate Start() exit, want 0", n)
	}
}
