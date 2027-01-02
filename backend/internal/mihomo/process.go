package mihomo

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/safego"
)

type ProcessManager struct {
	mu          sync.Mutex
	lifecycleMu sync.Mutex
	cmd         *exec.Cmd
	pid         int
	startTime   time.Time
	binaryPath  string
	managedDir  string
	configPath  string
	done        chan struct{}
	logs        []string
	desired     bool
	external    bool
	// crashHandler is invoked from waitProcess when the mihomo process exits
	// with a non-zero status AND desired == true (i.e. the exit was not
	// initiated by an admin-issued Stop). Wired in app/container.go to forward
	// to telegram.NotifyCrash. May be nil — callers must guard.
	crashHandler func(exitErr error)
	// applyMutex serializes crash-recovery restarts with Service.ApplyConfig
	// and rollback, so a background restart cannot race config replacement.
	applyMutex *sync.Mutex

	// versionMu guards the cached output of `mihomo -v`. The dashboard polls
	// status every second; re-execing the binary on every poll was a major
	// source of CPU/RSS spikes. The cache is keyed by path + mtime + size so a
	// replaced binary is re-probed automatically.
	versionMu    sync.Mutex
	versionCache *versionCacheEntry

	// consecutiveCrashes drives exponential backoff and a circuit breaker for
	// automatic restarts after an unexpected exit. Guarded by mu.
	consecutiveCrashes int
}

type versionCacheEntry struct {
	path    string
	modTime time.Time
	size    int64
	info    VersionInfo
}

// childProcessEnv returns the environment for Mihomo child processes. Panel
// runtime tuning variables must never leak into the core: GOMEMLIMIT/GOGC
// would force Mihomo onto the panel's small heap budget, and THREE_M_UI_*
// belongs to the panel only.
func filterChildEnv(env []string, prefixes ...string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		drop := false
		for _, prefix := range prefixes {
			if strings.HasSuffix(prefix, "_") {
				if strings.HasPrefix(key, prefix) {
					drop = true
					break
				}
			} else if key == prefix {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, entry)
		}
	}
	return out
}

func childProcessEnv() []string {
	return filterChildEnv(os.Environ(), "GOMEMLIMIT", "GOGC", "THREE_M_UI_")
}

var globalPM *ProcessManager
var pmOnce sync.Once

func GetProcessManager(binary, config string) *ProcessManager {
	pmOnce.Do(func() {
		globalPM = &ProcessManager{
			binaryPath: binary,
			configPath: config,
			logs:       make([]string, 0, 200),
		}
	})

	return globalPM
}

// NewProcessManager creates an independent process manager instance.
func NewProcessManager(binary, config string) *ProcessManager {
	return &ProcessManager{
		binaryPath: binary,
		configPath: config,
		logs:       make([]string, 0, 200),
	}
}

// SetCrashHandler registers a callback invoked when the managed mihomo process
// exits unexpectedly (non-zero exit code while desired == true). The handler
// is called from the waitProcess goroutine, so callers must not block on
// resources held by that goroutine (e.g. pm.mu). Pass nil to disable.
func (pm *ProcessManager) SetCrashHandler(fn func(exitErr error)) {
	pm.mu.Lock()
	pm.crashHandler = fn
	pm.mu.Unlock()
}

// SetApplyMutex shares the Service config-apply lock with the crash-recovery
// goroutine. Lock order is always applyMutex → lifecycleMu → mu; waitProcess
// closes done before taking applyMutex so Stop() never deadlocks.
func (pm *ProcessManager) SetApplyMutex(mu *sync.Mutex) {
	pm.mu.Lock()
	pm.applyMutex = mu
	pm.mu.Unlock()
}

// productionAllowedBinaryPrefixes is the hard-coded allowlist used in
// production. It prevents an attacker from tricking 3m-ui into executing an
// arbitrary file by manipulating the configured binary path.
var productionAllowedBinaryPrefixes = []string{
	"/usr/local/lib/3m-ui/",
	"/usr/local/bin/",
	"/usr/bin/",
	"/opt/",
}

// extraAllowedBinaryPrefixes is consulted by isAllowedBinaryPath in addition
// to the production list. Production code never sets this; unit tests may
// temporarily allow paths under t.TempDir() via AllowBinaryPathPrefixForTesting.
var extraAllowedBinaryPrefixes []string

// AllowBinaryPathPrefixForTesting appends a directory prefix that
// isAllowedBinaryPath will accept. Intended only for unit tests that need a
// fake mihomo binary under t.TempDir(). Callers should restore the previous
// state with the returned function (typically via t.Cleanup).
func AllowBinaryPathPrefixForTesting(prefix string) (restore func()) {
	prev := append([]string(nil), extraAllowedBinaryPrefixes...)
	clean := filepath.Clean(prefix)
	if clean != "" && !strings.HasSuffix(clean, string(filepath.Separator)) {
		clean += string(filepath.Separator)
	}
	extraAllowedBinaryPrefixes = append(extraAllowedBinaryPrefixes, clean)
	return func() {
		extraAllowedBinaryPrefixes = prev
	}
}

// isAllowedBinaryPath restricts where the Mihomo binary can reside.
func isAllowedBinaryPath(path string) bool {
	clean := filepath.Clean(path)
	for _, prefix := range productionAllowedBinaryPrefixes {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	for _, prefix := range extraAllowedBinaryPrefixes {
		if prefix != "" && strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}

func (pm *ProcessManager) BinaryPath() string {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.binaryPath
}
func (pm *ProcessManager) setBinaryPath(path string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.binaryPath = path
}
func (pm *ProcessManager) allowedBinary(path string) bool {
	if isAllowedBinaryPath(path) {
		return true
	}
	name := filepath.Base(path)
	return pm.managedDir != "" && filepath.Dir(path) == pm.managedDir && strings.HasPrefix(name, "mihomo-") && sha256Pattern.MatchString(strings.TrimPrefix(name, "mihomo-"))
}
func (pm *ProcessManager) GetVersion() (*VersionInfo, error) {
	binaryPath := pm.BinaryPath()
	info, err := os.Stat(binaryPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("mihomo binary not found: %s", binaryPath)
		}

		return nil, fmt.Errorf("failed to stat mihomo binary: %w", err)
	}

	if info.IsDir() {
		return nil, fmt.Errorf("mihomo binary path is a directory: %s", binaryPath)
	}
	if !pm.allowedBinary(binaryPath) {
		return nil, fmt.Errorf("mihomo binary path is not in allowed list: %s", binaryPath)
	}

	pm.versionMu.Lock()
	defer pm.versionMu.Unlock()

	if cached := pm.versionCache; cached != nil &&
		cached.path == binaryPath &&
		cached.modTime.Equal(info.ModTime()) &&
		cached.size == info.Size() {
		copy := cached.info
		return &copy, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, "-v")
	cmd.Env = childProcessEnv()

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("failed to run mihomo -v: %w", err)
	}

	output := strings.TrimSpace(out.String())
	parts := strings.Fields(output)

	version := "unknown"
	// Mihomo output has changed over time (for example, it may contain
	// both the product name and the version). Prefer the first token that
	// looks like a release version (including alpha builds), not fields[1].
	for _, part := range parts {
		if alphaVersion.MatchString(part) || (strings.HasPrefix(part, "v") && len(part) > 1 && strings.ContainsAny(part[1:], "0123456789")) {
			version = part
			break
		}
	}

	parsed := VersionInfo{
		Version: version,
		Commit:  "official-build",
		Build:   output,
	}
	pm.versionCache = &versionCacheEntry{
		path:    binaryPath,
		modTime: info.ModTime(),
		size:    info.Size(),
		info:    parsed,
	}
	copy := parsed
	return &copy, nil
}

func (pm *ProcessManager) ValidateConfig() error {
	pm.mu.Lock()
	binaryPath := pm.binaryPath
	configPath := pm.configPath
	pm.mu.Unlock()

	if binaryPath == "" || configPath == "" {
		return fmt.Errorf("mihomo binary or config path is empty")
	}

	info, err := os.Stat(binaryPath)
	if err != nil {
		return fmt.Errorf("mihomo binary unavailable: %w", err)
	}

	if info.IsDir() || info.Mode()&0111 == 0 {
		return fmt.Errorf("mihomo binary is not executable: %s", binaryPath)
	}

	if !pm.allowedBinary(binaryPath) {
		return fmt.Errorf("mihomo binary path is not in allowed list: %s", binaryPath)
	}

	cfgInfo, err := os.Stat(configPath)
	if err != nil {
		return fmt.Errorf("mihomo config not found: %s", configPath)
	}

	if cfgInfo.IsDir() || cfgInfo.Size() == 0 {
		return fmt.Errorf("mihomo config is empty: %s", configPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx,
		binaryPath,
		"-t",
		"-d",
		filepath.Dir(configPath),
		"-f",
		configPath,
	)
	cmd.Env = childProcessEnv()

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(out.String())

		if detail != "" {
			return fmt.Errorf(
				"mihomo configuration validation failed: %s",
				detail,
			)
		}

		return fmt.Errorf(
			"mihomo configuration validation failed: %w",
			err,
		)
	}

	return nil
}

// findExistingProcesses 查找已经运行的、使用相同 Mihomo binary + config 的进程。
func (pm *ProcessManager) findExistingProcesses() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}

	binary, err := filepath.EvalSymlinks(pm.BinaryPath())
	if err != nil {
		return nil
	}

	config := filepath.Clean(pm.configPath)

	configDir := filepath.Dir(config)

	var pids []int

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || pid == os.Getpid() {
			continue
		}

		base := filepath.Join("/proc", entry.Name())

		cmdline, err := os.ReadFile(
			filepath.Join(base, "cmdline"),
		)
		if err != nil {
			continue
		}

		args := strings.Split(
			string(cmdline),
			"\x00",
		)

		if len(args) < 2 {
			continue
		}

		// A core update or an in-place binary replace leaves the still-running
		// process with /proc/<pid>/exe pointing at "path (deleted)". EvalSymlinks
		// fails on that link, and skipping the PID makes the next panel start
		// launch a second core. The new core then cannot bind the listener ports
		// the orphan still holds.
		if !pm.exeMatchesManagedCore(pid, binary) {
			continue
		}

		matchedDir := false
		matchedConfig := false

		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "-d":
				if i+1 < len(args) {
					matchedDir =
						filepath.Clean(args[i+1]) == configDir
				}

			case "-f":
				if i+1 < len(args) {
					matchedConfig =
						filepath.Clean(args[i+1]) == config
				}
			}
		}

		if matchedDir && matchedConfig {
			pids = append(pids, pid)
		}
	}

	return pids
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}

	// A zombie still answers signal(0) but has already released its sockets.
	if raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		if i := strings.LastIndexByte(string(raw), ')'); i >= 0 && i+2 < len(raw) {
			if raw[i+2] == 'Z' {
				return false
			}
		}
	}

	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	return process.Signal(syscall.Signal(0)) == nil
}

// stopDuplicateProcesses picks the lowest PID to keep and terminates any extra
// Mihomo processes without holding pm.mu during the shutdown wait.
func (pm *ProcessManager) stopDuplicateProcesses(pids []int) int {
	if len(pids) == 0 {
		return 0
	}

	keep := pids[0]
	for _, pid := range pids[1:] {
		if pid < keep {
			keep = pid
		}
	}

	var dups []int
	for _, pid := range pids {
		if pid == keep {
			continue
		}
		dups = append(dups, pid)
		process, err := os.FindProcess(pid)
		if err == nil {
			_ = process.Signal(syscall.SIGTERM)
		}
		pm.mu.Lock()
		pm.appendLogLocked(
			fmt.Sprintf(
				"stopped duplicate Mihomo process PID %d; keeping PID %d",
				pid,
				keep,
			),
		)
		pm.mu.Unlock()
	}

	if len(dups) == 0 {
		return keep
	}

	// Wait for duplicate cores to release their listener sockets before
	// adopting the keeper. Otherwise a replacement core can keep failing to
	// bind the same port on every apply.
	deadline := time.Now().Add(3 * time.Second)
	for _, pid := range dups {
		for processAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if processAlive(pid) {
			if process, err := os.FindProcess(pid); err == nil {
				_ = process.Kill()
			}
		}
	}

	return keep
}

// adoptExistingPIDLocked records keep as the adopted Mihomo process.
func (pm *ProcessManager) adoptExistingPIDLocked(keep int) {
	pm.pid = keep
	pm.startTime = time.Now()
	pm.desired = true
	pm.external = true
	pm.cmd = nil
	pm.done = make(chan struct{})
}

func (pm *ProcessManager) Start() error {
	pm.lifecycleMu.Lock()
	defer pm.lifecycleMu.Unlock()
	pm.mu.Lock()
	pm.consecutiveCrashes = 0
	pm.mu.Unlock()
	return pm.start()
}

func (pm *ProcessManager) start() error {
	pm.mu.Lock()

	if pm.isRunning() {
		pid := pm.pid

		pm.mu.Unlock()

		return fmt.Errorf(
			"mihomo is already running (PID: %d)",
			pid,
		)
	}

	binaryPath := pm.binaryPath
	configPath := pm.configPath

	pm.mu.Unlock()

	info, err := os.Stat(binaryPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(
				"mihomo binary not found: %s",
				binaryPath,
			)
		}

		return fmt.Errorf(
			"failed to stat mihomo binary: %w",
			err,
		)
	}

	if info.IsDir() || info.Mode()&0111 == 0 {
		return fmt.Errorf(
			"mihomo binary is not executable: %s",
			binaryPath,
		)
	}

	if !pm.allowedBinary(binaryPath) {
		return fmt.Errorf(
			"mihomo binary path is not in allowed list: %s",
			binaryPath,
		)
	}

	cfgInfo, err := os.Stat(configPath)
	if err != nil {
		return fmt.Errorf(
			"mihomo config not found: %s",
			configPath,
		)
	}

	if cfgInfo.IsDir() || cfgInfo.Size() == 0 {
		return fmt.Errorf(
			"mihomo config is empty: %s",
			configPath,
		)
	}

	// findExistingProcesses scans /proc and is slow I/O. Do NOT hold pm.mu
	// during the scan — it blocks Logs()/Status()/Stop() and any other caller
	// that needs the lock. The result depends only on binaryPath/configPath,
	// which are immutable after construction, so it can be computed before the
	// lock is acquired. Only the subsequent state mutation needs the lock.
	existing := pm.findExistingProcesses()
	if len(existing) > 0 {
		keep := pm.stopDuplicateProcesses(existing)

		pm.mu.Lock()
		if pm.isRunning() {
			pid := pm.pid
			pm.mu.Unlock()
			return fmt.Errorf(
				"mihomo is already running (PID: %d)",
				pid,
			)
		}
		pm.adoptExistingPIDLocked(keep)
		done := pm.done
		pm.appendLogLocked(
			fmt.Sprintf(
				"adopted existing Mihomo process PID %d",
				keep,
			),
		)
		pm.mu.Unlock()

		safego.Go("mihomo watch-adopted", func() { pm.watchAdopted(keep, done) })
		return nil
	}

	cmd := exec.Command(
		binaryPath,
		"-d",
		filepath.Dir(configPath),
		"-f",
		configPath,
	)
	cmd.Env = childProcessEnv()

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	writer := &processLogWriter{
		pm: pm,
	}

	cmd.Stdout = writer
	cmd.Stderr = writer

	if err := cmd.Start(); err != nil {
		return fmt.Errorf(
			"failed to start mihomo: %w",
			err,
		)
	}

	pm.mu.Lock()

	pm.cmd = cmd
	pm.pid = cmd.Process.Pid
	pm.startTime = time.Now()
	pm.done = make(chan struct{})
	// Leave desired=false during the initial 500ms startup probe so an
	// immediate exit is reported synchronously by start() instead of racing
	// handleProcessExit into firing crash recovery / crash notifications.
	pm.desired = false
	pm.external = false

	done := pm.done

	pm.mu.Unlock()

	safego.Go("mihomo wait-process", func() { pm.waitProcess(cmd, done) })

	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}

	// handleProcessExit closes done under pm.mu. If the exit was recorded
	// before the startup probe finished, recovery was suppressed and start
	// must report a failure, even when the timer fired first.
	pm.mu.Lock()
	defer pm.mu.Unlock()
	select {
	case <-done:
		if pm.cmd == cmd {
			pm.cmd = nil
			pm.pid = 0
			pm.startTime = time.Time{}
			pm.done = nil
			pm.desired = false
		}
		return fmt.Errorf(
			"mihomo exited immediately; check logs",
		)
	default:
		if pm.cmd == cmd {
			pm.desired = true
		}
		return nil
	}
}

func (pm *ProcessManager) waitProcess(
	cmd *exec.Cmd,
	done chan struct{},
) {
	err := cmd.Wait()
	pm.handleProcessExit(cmd, done, err)
}

// watchAdopted monitors a pre-existing Mihomo process that was adopted rather
// than spawned by this panel. Without it an adopted core could die silently
// and never trigger crash recovery or status refresh.
func (pm *ProcessManager) watchAdopted(pid int, done chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		select {
		case <-done:
			return
		default:
		}
		if !processAlive(pid) || !pm.matchesMihomoExe(pid) {
			pm.handleProcessExit(nil, done, fmt.Errorf("adopted process PID %d exited", pid))
			return
		}
	}
}

const (
	stableRunDuration   = 30 * time.Second
	maxCrashRestarts    = 8
	maxCrashBackoff     = 5 * time.Minute
	initialCrashBackoff = 2 * time.Second
)

func crashBackoff(consecutive int) time.Duration {
	delay := initialCrashBackoff
	for i := 1; i < consecutive && delay < maxCrashBackoff; i++ {
		delay *= 2
	}
	if delay > maxCrashBackoff {
		delay = maxCrashBackoff
	}
	return delay
}

func (pm *ProcessManager) handleProcessExit(
	cmd *exec.Cmd,
	done chan struct{},
	err error,
) {
	pm.mu.Lock()

	if err != nil {
		pm.appendLogLocked(
			fmt.Sprintf(
				"process exited: %v",
				err,
			),
		)
	} else {
		pm.appendLogLocked(
			"process exited",
		)
	}

	restart :=
		pm.desired &&
			pm.cmd == cmd

	crashes := 0
	if pm.cmd == cmd {
		if time.Since(pm.startTime) >= stableRunDuration {
			pm.consecutiveCrashes = 0
		}
		if err != nil {
			pm.consecutiveCrashes++
		}
		crashes = pm.consecutiveCrashes
		if crashes > maxCrashRestarts {
			pm.desired = false
			restart = false
			pm.appendLogLocked(
				fmt.Sprintf(
					"automatic restart suspended after %d consecutive crashes",
					crashes,
				),
			)
		}
	}

	// Crash notification: only fire on a non-zero exit while desired == true
	// (intentional Stop sets desired=false first). Captured inside the lock
	// so the handler invocation is consistent with the exit verdict and does
	// not race a concurrent Stop. Dispatched asynchronously so a slow or
	// unreachable Telegram endpoint can never delay process recovery.
	crashed := err != nil && pm.desired
	crashHandler := pm.crashHandler
	applyMu := pm.applyMutex

	close(done)
	pm.mu.Unlock()

	if crashed && crashHandler != nil && crashes <= 3 {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					pm.mu.Lock()
					pm.appendLogLocked(fmt.Sprintf("crash handler panic: %v", r))
					pm.mu.Unlock()
				}
			}()
			crashHandler(err)
		}()
	}

	if !restart {
		return
	}

	time.Sleep(crashBackoff(crashes))

	// Serialize crash recovery with config replacement/rollback so a
	// background restart cannot resurrect an outdated core or overwrite a
	// candidate config while ApplyConfig is still validating listeners.
	if applyMu != nil {
		applyMu.Lock()
		defer applyMu.Unlock()
	}

	// A stopped/replaced process must not revive after an updater rolls back.
	pm.lifecycleMu.Lock()
	defer pm.lifecycleMu.Unlock()
	pm.mu.Lock()
	wanted := pm.desired && pm.cmd == cmd
	pm.mu.Unlock()
	if !wanted {
		return
	}
	if pm.IsRunning() {
		return
	}

	if err := pm.ValidateConfig(); err != nil {
		pm.mu.Lock()

		pm.appendLogLocked(
			fmt.Sprintf(
				"automatic restart blocked by config validation: %v",
				err,
			),
		)

		pm.mu.Unlock()

		return
	}

	if err := pm.start(); err != nil {
		pm.mu.Lock()

		pm.appendLogLocked(
			fmt.Sprintf(
				"automatic restart failed: %v",
				err,
			),
		)

		pm.mu.Unlock()
	}
}

func (pm *ProcessManager) Stop() error {
	pm.mu.Lock()
	pm.consecutiveCrashes = 0
	pm.mu.Unlock()
	pm.lifecycleMu.Lock()
	defer pm.lifecycleMu.Unlock()
	return pm.stop()
}

// matchesMihomoExe guards external/adopted PIDs against PID reuse: the process
// executable must still belong to this panel's Mihomo binary, including a core
// whose on-disk binary was replaced while the process kept running.
func (pm *ProcessManager) matchesMihomoExe(pid int) bool {
	binary, err := filepath.EvalSymlinks(pm.BinaryPath())
	if err != nil {
		// The configured binary can disappear while an adopted core is still
		// running. Fall back to the configured path so Stop can still identify
		// and signal that process instead of waiting forever.
		binary = filepath.Clean(pm.BinaryPath())
	}
	return pm.exeMatchesManagedCore(pid, binary)
}

// procExePath returns the executable path of pid. Linux appends " (deleted)"
// when the inode was unlinked or replaced; that suffix is not part of the path.
func procExePath(pid int) (string, bool) {
	raw, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	if err != nil {
		return "", false
	}
	raw = strings.TrimSuffix(raw, " (deleted)")
	if raw == "" {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(raw); err == nil {
		return resolved, true
	}
	return filepath.Clean(raw), true
}

// exeMatchesManagedCore reports whether pid is this panel's Mihomo. The current
// binary path is the normal case. A replaced binary still matches when the
// recorded executable path is the configured path or another mihomo artifact in
// the same managed directory, because the process keeps serving the old inode.
func (pm *ProcessManager) exeMatchesManagedCore(pid int, binary string) bool {
	exe, ok := procExePath(pid)
	if !ok {
		return false
	}
	if exe == binary || exe == filepath.Clean(pm.BinaryPath()) {
		return true
	}
	base := filepath.Base(exe)
	dir := filepath.Dir(exe)
	if dir == filepath.Dir(binary) && (base == filepath.Base(binary) || base == "mihomo" || strings.HasPrefix(base, "mihomo-")) {
		return true
	}
	if pm.managedDir != "" && dir == pm.managedDir && (base == "mihomo" || strings.HasPrefix(base, "mihomo-")) {
		return true
	}
	return false
}

// signalProcess sends sig to the managed process without ever signalling our
// own process group. Managed children were started with Setpgid=true so their
// PGID equals their PID; only that dedicated group may be signalled. Adopted
// external processes are signalled by single PID after verifying their exe.
func (pm *ProcessManager) signalProcess(pid int, cmd *exec.Cmd, external bool, sig syscall.Signal) {
	if pid <= 0 {
		return
	}
	if external || cmd == nil {
		if external && !pm.matchesMihomoExe(pid) {
			return
		}
		_ = syscall.Kill(pid, sig)
		return
	}
	if pgid, err := syscall.Getpgid(pid); err == nil && pgid > 0 &&
		pgid == pid && pgid != syscall.Getpgrp() {
		if err := syscall.Kill(-pgid, sig); err == nil {
			return
		}
	}
	if cmd.Process != nil {
		if sig == syscall.SIGKILL {
			_ = cmd.Process.Kill()
		} else {
			_ = cmd.Process.Signal(sig)
		}
	}
}

func (pm *ProcessManager) stop() error {
	pm.mu.Lock()

	if !pm.isRunning() {
		pm.desired = false
		pm.consecutiveCrashes = 0

		pm.mu.Unlock()

		return fmt.Errorf(
			"mihomo is not running",
		)
	}

	pid := pm.pid
	cmd := pm.cmd
	done := pm.done
	external := pm.external

	pm.desired = false
	pm.consecutiveCrashes = 0

	pm.mu.Unlock()

	pm.signalProcess(pid, cmd, external, syscall.SIGTERM)

	if done != nil {
		select {
		case <-done:

		case <-time.After(5 * time.Second):
			pm.signalProcess(pid, cmd, external, syscall.SIGKILL)

			if cmd != nil && cmd.Process != nil {
				_ = cmd.Process.Kill()
			}

			select {
			case <-done:
			case <-time.After(5 * time.Second):
				// Never hold lifecycleMu forever if the watcher cannot observe
				// the exit. A later Start still scans /proc for a surviving core.
			}
		}
	} else {
		deadline :=
			time.Now().Add(5 * time.Second)

		for processAlive(pid) &&
			time.Now().Before(deadline) {

			time.Sleep(
				100 * time.Millisecond,
			)
		}

		if processAlive(pid) {
			pm.signalProcess(pid, cmd, external, syscall.SIGKILL)
		}
	}

	pm.mu.Lock()

	if pm.pid == pid {
		pm.cmd = nil
		pm.pid = 0
		pm.startTime = time.Time{}
		pm.done = nil
		pm.external = false
	}

	pm.mu.Unlock()

	return nil
}

func (pm *ProcessManager) Restart() error {
	pm.lifecycleMu.Lock()
	defer pm.lifecycleMu.Unlock()

	if pm.IsRunning() {
		if err := pm.stop(); err != nil {
			return fmt.Errorf(
				"failed to stop before restart: %w",
				err,
			)
		}
	} else if pids := pm.findExistingProcesses(); len(pids) > 0 {
		// The panel restarted and has not adopted the surviving core yet.
		// Adopt it just long enough to stop it; otherwise start() would adopt
		// the old process instead of applying the new config/secret.
		pid := pm.stopDuplicateProcesses(pids)
		pm.mu.Lock()
		pm.adoptExistingPIDLocked(pid)
		done := pm.done
		pm.mu.Unlock()
		safego.Go("mihomo watch-adopted", func() { pm.watchAdopted(pid, done) })
		if err := pm.stop(); err != nil {
			return fmt.Errorf(
				"failed to stop existing mihomo before restart: %w",
				err,
			)
		}
	}

	if err := pm.ValidateConfig(); err != nil {
		return err
	}

	pm.mu.Lock()
	pm.consecutiveCrashes = 0
	pm.mu.Unlock()

	return pm.start()
}

func (pm *ProcessManager) IsRunning() bool {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	return pm.isRunning()
}

func (pm *ProcessManager) isRunning() bool {
	if pm.pid == 0 {
		return false
	}

	if pm.done != nil {
		select {
		case <-pm.done:
			return false

		default:
		}
	}

	return processAlive(pm.pid)
}

func (pm *ProcessManager) Status() (*StatusResponse, error) {
	pm.mu.Lock()

	running := pm.isRunning()
	pid := pm.pid
	startTime := pm.startTime

	pm.mu.Unlock()

	versionStr := "unknown"

	if vInfo, err := pm.GetVersion(); err == nil &&
		vInfo != nil {

		versionStr = vInfo.Version
	}

	uptime := "0s"

	if running && !startTime.IsZero() {
		uptime =
			formatDuration(
				time.Since(startTime),
			)
	}

	return &StatusResponse{
		Running: running,
		Version: versionStr,
		PID:     pid,
		Uptime:  uptime,
	}, nil
}

func (pm *ProcessManager) Logs() []string {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	out := make(
		[]string,
		len(pm.logs),
	)

	copy(
		out,
		pm.logs,
	)

	return out
}

// storedLogLineTime returns the RFC3339 prefix written by appendLogLocked.
func storedLogLineTime(line string) (time.Time, bool) {
	idx := strings.IndexByte(line, ' ')
	if idx < 20 {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339, line[:idx])
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

// LogCount returns the number of buffered Mihomo log lines.
func (pm *ProcessManager) LogCount() int {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return len(pm.logs)
}

// ClearLogs drops every buffered Mihomo log line and returns how many were
// dropped. The running core is not affected; new output keeps being appended.
func (pm *ProcessManager) ClearLogs() int {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	n := len(pm.logs)
	pm.logs = nil
	return n
}

// DropLogsBefore removes buffered Mihomo log lines older than cutoff and
// returns how many were removed.
func (pm *ProcessManager) DropLogsBefore(cutoff time.Time) int {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	kept := pm.logs[:0]
	removed := 0
	for _, line := range pm.logs {
		ts, ok := storedLogLineTime(line)
		if ok && ts.Before(cutoff) {
			removed++
			continue
		}
		kept = append(kept, line)
	}
	clear(pm.logs[len(kept):])
	pm.logs = kept
	if removed > 0 && len(pm.logs) == 0 {
		pm.logs = nil
	}
	return removed
}

func (pm *ProcessManager) appendLogLocked(line string) {
	line = strings.TrimSpace(line)

	if line == "" {
		return
	}

	pm.logs = append(
		pm.logs,
		time.Now().Format(time.RFC3339)+" "+line,
	)

	if len(pm.logs) > 200 {
		pm.logs =
			pm.logs[len(pm.logs)-200:]
	}
}

type processLogWriter struct {
	pm *ProcessManager
}

func (w *processLogWriter) Write(
	p []byte,
) (int, error) {

	lines :=
		strings.Split(
			string(p),
			"\n",
		)

	w.pm.mu.Lock()
	defer w.pm.mu.Unlock()

	for _, line := range lines {
		w.pm.appendLogLocked(line)
	}

	return len(p), nil
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)

	h := d / time.Hour
	d -= h * time.Hour

	m := d / time.Minute
	d -= m * time.Minute

	s := d / time.Second

	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}

	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}

	return fmt.Sprintf("%ds", s)
}

// quiesce is an idempotent stop for a version switch, including crashed cores.
func (pm *ProcessManager) quiesce() error {
	pm.lifecycleMu.Lock()
	defer pm.lifecycleMu.Unlock()
	if pm.IsRunning() {
		return pm.stop()
	}
	pm.mu.Lock()
	pm.desired = false
	pm.mu.Unlock()
	return nil
}
