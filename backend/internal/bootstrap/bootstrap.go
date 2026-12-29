// Package bootstrap owns the shared first-run initialization for native and
// container installations. It never replaces an existing administrator.
package bootstrap

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/kazeyukiro/3m-ui/backend/internal/auth"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"gorm.io/gorm"
)

type Result struct {
	Config      *config.Config
	DB          *gorm.DB
	Created     bool
	Username    string
	Password    string
	serviceLock *os.File
}

func (r *Result) Close() {
	if pool, err := r.DB.DB(); err == nil {
		_ = pool.Close()
	}
	if r.serviceLock != nil {
		_ = r.serviceLock.Close()
	}
}

func Initialize(path string) (*Result, error) {
	return initialize(path, false)
}

// InitializeService is the only entry point allowed to consume a restore
// request. Hold the lock until exit, including the time between HTTP 202 and
// process termination, so a second panel cannot swap files on a running one.
func InitializeService(path string) (*Result, error) {
	return initialize(path, true)
}

func initialize(path string, service bool) (*Result, error) {
	if err := config.EnsureConfig(path); err != nil {
		return nil, fmt.Errorf("initialize configuration: %w", err)
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		return nil, fmt.Errorf("load configuration: %w", err)
	}
	if !service {
		if _, err := os.Stat(cfg.Database.Path + ".restore"); !os.IsNotExist(err) {
			return nil, fmt.Errorf("pending database restore requires a service restart")
		}
		return initializeDB(cfg)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Database.Path), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(cfg.Database.Path+".service.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("cannot acquire exclusive panel lock: %w", err)
	}
	var result *Result
	open := func() error {
		var err error
		result, err = initializeDB(cfg)
		return err
	}
	paths := system.BackupPaths{DatabasePath: cfg.Database.Path, MihomoConfig: cfg.Mihomo.Config}
	if err := system.ApplyPendingRestore(paths, open, func() { result.Close() }); err != nil {
		lock.Close()
		return nil, err
	}
	result.serviceLock = lock
	return result, nil
}

func initializeDB(cfg *config.Config) (*Result, error) {
	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		return nil, fmt.Errorf("initialize database: %w", err)
	}
	created, username, password, err := auth.EnsureAdmin(db, cfg.Database.Path)
	if err != nil {
		if sqlDB, closeErr := db.DB(); closeErr == nil {
			sqlDB.Close()
		}
		return nil, fmt.Errorf("initialize administrator: %w", err)
	}
	return &Result{Config: cfg, DB: db, Created: created, Username: username, Password: password}, nil
}

// PrintCredentials is deliberately limited to creation. Re-running init or
// restarting a container cannot reveal or reset an existing user's password.
func (r *Result) PrintCredentials(w io.Writer) {
	if r.Created {
		fmt.Fprintf(w, "Initial administrator: %s\nInitial password: %s\nChange this password on first login. It will not be displayed again.\n", r.Username, r.Password)
	}
}
