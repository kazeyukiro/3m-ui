package mihomo

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	dbconfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
)

type Service struct {
	updater *coreUpdater
	pm      *ProcessManager
	cm      *ConfigManager
	// applyMu serializes configuration replacement, backup rotation, validation,
	// and process restart. Multiple API routes can call ApplyConfig concurrently.
	applyMu             sync.Mutex
	connectionCheckMu   sync.Mutex
	connectionResultsMu sync.Mutex
	connectionResults   map[uint]cachedConnectionCheck
}

func NewService(cfg *config.Config) *Service {
	if cfg == nil {
		return &Service{}
	}
	svc := &Service{pm: NewProcessManager(cfg.Mihomo.Binary, cfg.Mihomo.Config), cm: NewConfigManager(cfg.Mihomo.Config)}
	// Crash-recovery restarts must be serialized with config replacement and
	// rollback so they cannot race an apply and leave the core on a stale YAML.
	svc.pm.SetApplyMutex(&svc.applyMu)
	svc.initCoreUpdater(cfg.Mihomo.Config)
	return svc
}

// SetCrashHandler forwards a crash-notification callback to the underlying
// ProcessManager. Safe to call before Start(); a nil service or pm is a
// no-op so callers (e.g. app/container.go) can wire unconditionally after
// NewService without guarding against the cfg==nil degenerate service.
func (s *Service) SetCrashHandler(fn func(exitErr error)) {
	if s == nil || s.pm == nil {
		return
	}
	s.pm.SetCrashHandler(fn)
}
func (s *Service) StartMihomo() error {
	if s == nil || s.pm == nil {
		return fmt.Errorf("mihomo service not initialized")
	}
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}

	if err := s.pm.ValidateConfig(); err != nil {
		return err
	}
	return s.pm.Start()
}

func (s *Service) StopMihomo() error {
	if s == nil || s.pm == nil {
		return fmt.Errorf("mihomo service not initialized")
	}
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}

	return s.pm.Stop()
}

func (s *Service) RestartMihomo() error {
	if s == nil || s.pm == nil {
		return fmt.Errorf("mihomo service not initialized")
	}
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}

	return s.pm.Restart()
}
func (s *Service) GetStatus() (*StatusResponse, error) {
	if s == nil || s.pm == nil {
		return nil, fmt.Errorf("mihomo service not initialized")
	}
	return s.pm.Status()
}

// ActiveConfig returns the committed disk file, never a candidate under validation.
func (s *Service) ActiveConfig() (string, error) {
	if s == nil || s.cm == nil {
		return "", fmt.Errorf("mihomo service not initialized")
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return s.cm.ReadConfig()
}

func (s *Service) SaveConfig(content string) error {
	if s == nil || s.cm == nil {
		return fmt.Errorf("mihomo service not initialized")
	}
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}

	old, readErr := s.cm.ReadConfig()
	hadOld := readErr == nil
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) && !os.IsNotExist(readErr) {
		return fmt.Errorf("read current Mihomo config: %w", readErr)
	}
	if err := s.cm.SaveConfig(content); err != nil {
		return err
	}
	if s.pm == nil {
		return nil
	}
	if err := s.pm.ValidateConfig(); err != nil {
		if hadOld {
			_ = s.cm.SaveConfig(old)
			dbconfig.SyncControllerSecretFromConfig(old)
		} else {
			_ = os.Remove(s.cm.configPath)
		}
		return err
	}
	return nil
}

// ApplyConfig rotates the rollback point only after a distinct config is active.
func (s *Service) ApplyConfig(content string) error {
	if s == nil || s.cm == nil {
		return fmt.Errorf("mihomo service not initialized")
	}
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return s.applyConfigLocked(content)
}

func (s *Service) applyConfigLocked(content string) error {
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	old, readErr := s.cm.ReadConfig()
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return fmt.Errorf("read current Mihomo config: %w", readErr)
	}
	changed := readErr != nil || content != old
	var previous string
	if changed && readErr == nil {
		var err error
		previous, err = s.cm.stage(old)
		if err != nil {
			return fmt.Errorf("stage previous Mihomo config: %w", err)
		}
		defer func() {
			if previous != "" {
				_ = os.Remove(previous)
			}
		}()
	}
	if changed {
		if err := s.cm.SaveConfig(content); err != nil {
			return err
		}
	}
	wasRunning := s.pm != nil && (s.pm.IsRunning() || len(s.pm.findExistingProcesses()) > 0)
	hadCoreBefore := wasRunning
	undo := func(cause error, activated bool) error {
		// The rollback commits `old` back to disk (or leaves it there). Align
		// the controller secret with that file before any restart so the panel
		// API never starts returning 401 against the restored core.
		dbconfig.SyncControllerSecretFromConfig(old)
		// If no core existed before this apply, any core running now was
		// started by this failed attempt and must be stopped. Do not mistake
		// it for a pre-existing core that should be restarted with old config.
		if activated && !hadCoreBefore && s.pm.IsRunning() {
			cause = errors.Join(cause, s.pm.Stop())
		}
		if previous != "" {
			if err := os.Rename(previous, s.cm.configPath); err != nil {
				recoveryPath := previous
				previous = "" // keep the staged copy for manual recovery
				return errors.Join(cause, fmt.Errorf("restore previous config from %s: %w", recoveryPath, err))
			}
		} else if readErr != nil {
			cause = errors.Join(cause, os.Remove(s.cm.configPath))
		}
		if activated && hadCoreBefore && readErr == nil {
			if err := s.startAndCheckListeners(old, true); err != nil {
				return errors.Join(cause, fmt.Errorf("restart previous configuration: %w", err))
			}
		}
		return cause
	}
	if s.pm != nil {
		if err := s.pm.ValidateConfig(); err != nil {
			return undo(fmt.Errorf("validate Mihomo configuration: %w", err), false)
		}
		// An identical file may have been saved without starting the core.
		if err := s.startAndCheckListeners(content, wasRunning); err != nil {
			return undo(fmt.Errorf("apply Mihomo configuration: %w", err), true)
		}
	}
	if previous != "" {
		if err := os.Rename(previous, s.cm.configPath+".bak"); err != nil {
			return undo(fmt.Errorf("commit Mihomo config backup: %w", err), s.pm != nil)
		}
	}
	// Adopt the secret from the committed YAML so a manual edit submitted via
	// the config editor cannot leave the panel calling the core with 401.
	dbconfig.SyncControllerSecretFromConfig(content)
	return nil
}

func (s *Service) startAndCheckListeners(content string, restart bool) error {
	var err error
	if restart {
		err = s.pm.Restart()
	} else {
		err = s.pm.Start()
	}
	if err != nil {
		return err
	}
	return s.waitForListeners(content)
}

func (s *Service) RollbackConfig() error {
	if s == nil || s.cm == nil {
		return fmt.Errorf("mihomo service not initialized")
	}
	if err := s.coreMutationAllowed(); err != nil {
		return err
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	backup, err := os.ReadFile(s.cm.configPath + ".bak")
	if err != nil {
		return fmt.Errorf("read Mihomo config backup: %w", err)
	}
	return s.applyConfigLocked(string(backup))
}

// LogCount returns the number of buffered Mihomo log lines.
func (s *Service) LogCount() int {
	if s == nil || s.pm == nil {
		return 0
	}
	return s.pm.LogCount()
}

// ClearLogs empties the in-memory Mihomo log buffer and returns the number of
// removed lines.
func (s *Service) ClearLogs() int {
	if s == nil || s.pm == nil {
		return 0
	}
	return s.pm.ClearLogs()
}

// DropLogsBefore removes buffered Mihomo log lines older than cutoff.
func (s *Service) DropLogsBefore(cutoff time.Time) int {
	if s == nil || s.pm == nil {
		return 0
	}
	return s.pm.DropLogsBefore(cutoff)
}

func (s *Service) GetLogs() ([]LogResponse, error) {
	if s == nil || s.pm == nil {
		return nil, fmt.Errorf("mihomo service not initialized")
	}
	lines := s.pm.Logs()
	result := make([]LogResponse, 0, len(lines))
	for _, line := range lines {
		ts, payload := parseStoredLogLine(line)
		result = append(result, LogResponse{
			Timestamp: ts,
			Level:     inferLogLevel(payload),
			Payload:   payload,
		})
	}
	return result, nil
}

// parseStoredLogLine extracts the RFC3339 timestamp prefix that
// appendLogLocked writes at the start of every stored log line. The stored
// format is "<RFC3339> <line>". When the prefix parses as a valid RFC3339
// timestamp, it is returned as `ts` and the remainder (after the separating
// space) is returned as `payload`. When the line does not start with a
// parseable timestamp, time.Now() is used as a fallback (matching the
// original behaviour) and the whole line becomes the payload.
func parseStoredLogLine(line string) (time.Time, string) {
	// RFC3339 timestamps are at least 20 characters ("2006-01-02T15:04:05Z")
	// and are followed by a single space before the actual log payload.
	idx := strings.IndexByte(line, ' ')
	if idx < 20 {
		return time.Now(), line
	}
	ts, err := time.Parse(time.RFC3339, line[:idx])
	if err != nil {
		return time.Now(), line
	}
	return ts, strings.TrimPrefix(line[idx+1:], " ")
}

// inferLogLevel maps common mihomo log prefixes to a log level. mihomo emits
// lines such as "[INFO] ...", "INFO[0001] ...", "ERROR ...", "WARN ...", or
// "DEBUG ...". Returns "info" (the historical default) when no known prefix
// is found.
func inferLogLevel(payload string) string {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return "info"
	}
	upper := strings.ToUpper(strings.TrimPrefix(trimmed, "["))
	switch {
	case strings.HasPrefix(upper, "ERROR"), strings.HasPrefix(upper, "FATAL"):
		return "error"
	case strings.HasPrefix(upper, "WARN"):
		return "warning"
	case strings.HasPrefix(upper, "DEBUG"):
		return "debug"
	case strings.HasPrefix(upper, "INFO"):
		return "info"
	}
	return "info"
}

// BinaryPath reports the selected persistent core or the bundled fallback.
func (s *Service) BinaryPath() string { return s.pm.BinaryPath() }
