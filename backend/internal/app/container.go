package app

import (
	"log"
	"path/filepath"
	"sync"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/healthcheck"
	"github.com/kazeyukiro/3m-ui/backend/internal/listener"
	"github.com/kazeyukiro/3m-ui/backend/internal/logclean"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	dbconfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/node"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"github.com/kazeyukiro/3m-ui/backend/internal/telegram"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

type Container struct {
	DB                *gorm.DB
	Config            *config.Config
	Mihomo            *mihomo.Service
	Listener          *listener.Service
	Node              *node.Service
	User              *user.Service
	Traffic           *traffic.Service
	TrafficCollector  *traffic.Collector
	TrafficScheduler  *traffic.Scheduler
	System            *system.Service
	ConfigEngine      *dbconfig.ConfigEngine
	TelegramBot       *telegram.Bot
	TelegramScheduler *telegram.Scheduler
	HealthMonitor     *healthcheck.Monitor
	LogCleaner        *logclean.Manager

	startOnce sync.Once
}

func NewContainer(db *gorm.DB, cfg *config.Config) *Container {
	mihomoSvc := mihomo.NewService(cfg)
	// Wire crash notification: when the mihomo process exits unexpectedly
	// (non-zero exit while desired==true), emit a Telegram alert.
	mihomoSvc.SetCrashHandler(func(exitErr error) {
		telegram.NotifyCrash(db, exitErr)
	})
	listenerSvc := listener.NewService(db, cfg.Mihomo.Config, mihomoSvc)
	nodeSvc := node.NewService(db, cfg.Mihomo.Config, mihomoSvc)
	nodeSvc.SetRegenerator(listenerSvc)
	userSvc := user.NewService(db)
	systemSvc := system.NewService()
	// One queue owns both transient failures and core-update contention.
	// Regenerate on each attempt, never replay a stale YAML snapshot.
	userSvc.SetCredentialsChangedHandler(nodeSvc.RegenerateConfig)

	trafficSvc := traffic.NewService()
	userTraffic := traffic.NewUserService(db)
	collector := traffic.NewCollectorFromDefaults(db, trafficSvc, userTraffic)
	enforcer := traffic.NewEnforcer(db, nodeSvc)
	scheduler := traffic.NewScheduler(collector, enforcer, 0)
	scheduler.SetNotifier(telegram.NewNotifier(db))

	tgBot := telegram.NewBot(db, mihomoSvc, userSvc)

	tgScheduler := telegram.NewScheduler(db, mihomoSvc, userSvc, systemSvc, cfg.Database.Path, cfg.Mihomo.Config)

	// Tunnel health watchdog. Opt-in: it only probes/restarts when persisted
	// settings have Enabled=true. The adapter uses the mihomo.Service API so
	// all existing restart guards (core-update busy, config validation,
	// lifecycle serialization) are honoured.
	healthCore := &healthCoreAdapter{svc: mihomoSvc}
	healthMonitor := healthcheck.NewMonitor(nil, healthCore)
	if saved, err := healthcheck.LoadSettings(db); err == nil {
		healthMonitor.Apply(saved)
	} else {
		log.Printf("[WARNING] load tunnel health settings failed: %v; monitor stays disabled", err)
	}

	dataDir := filepath.Dir(cfg.Database.Path)
	logCleaner := logclean.New(db, mihomoSvc, dataDir, logclean.DefaultLogFiles(dataDir))

	return &Container{
		DB:                db,
		Config:            cfg,
		Mihomo:            mihomoSvc,
		Listener:          listenerSvc,
		Node:              nodeSvc,
		User:              userSvc,
		Traffic:           trafficSvc,
		TrafficCollector:  collector,
		TrafficScheduler:  scheduler,
		System:            systemSvc,
		ConfigEngine:      dbconfig.NewConfigEngine(db),
		TelegramBot:       tgBot,
		TelegramScheduler: tgScheduler,
		HealthMonitor:     healthMonitor,
		LogCleaner:        logCleaner,
	}
}

// Start launches the background goroutines owned by the container. It is
// intentionally separate from NewContainer so callers can finish one-time
// wiring (credential provider, cert hydration, initial Mihomo apply) before
// polling loops begin reading live state. Safe to call multiple times.
func (c *Container) Start() {
	if c == nil {
		return
	}
	c.startOnce.Do(func() {
		if c.TrafficScheduler != nil {
			c.TrafficScheduler.Start()
		}
		if c.TelegramBot != nil {
			c.TelegramBot.Start()
		}
		if c.TelegramScheduler != nil {
			c.TelegramScheduler.Start()
		}
		if c.HealthMonitor != nil {
			c.HealthMonitor.Start()
		}
		if c.LogCleaner != nil {
			c.LogCleaner.Start()
		}
	})
}

func (c *Container) RouterDeps() router.Deps {
	return router.Deps{
		LogCleaner:       c.LogCleaner,
		DB:               c.DB,
		Config:           c.Config,
		Mihomo:           c.Mihomo,
		Traffic:          c.Traffic,
		TrafficCollector: c.TrafficCollector,
		User:             c.User,
		Node:             c.Node,
		Listener:         c.Listener,
		System:           c.System,
		HealthMonitor:    c.HealthMonitor,
	}
}

// Shutdown gracefully stops the background goroutines started by Start()
// (traffic scheduler, Telegram bot long-poll loop, Telegram scheduler, health
// monitor). It is safe to call even when some components are nil or were
// never started; Stop is idempotent via sync.Once.
func (c *Container) Shutdown() {
	if c == nil {
		return
	}
	if c.User != nil {
		c.User.SetCredentialsChangedHandler(nil)
	}
	if c.TrafficScheduler != nil {
		c.TrafficScheduler.Stop()
	}
	if c.TelegramBot != nil {
		c.TelegramBot.Stop()
	}
	if c.TelegramScheduler != nil {
		c.TelegramScheduler.Stop()
	}
	if c.HealthMonitor != nil {
		c.HealthMonitor.Stop()
	}
	if c.LogCleaner != nil {
		c.LogCleaner.Stop()
	}
	// Mihomo is started with its own process group, so a panel exit does not
	// reliably reap it on every service manager. Leaving it running lets the
	// next panel start race the old listener ports, which shows up as
	// "listener did not start" and "address already in use".
	if c.Mihomo != nil {
		_ = c.Mihomo.StopMihomo()
	}
}
