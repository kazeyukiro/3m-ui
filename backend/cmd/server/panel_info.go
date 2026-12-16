package main

import (
	"fmt"
	"io"
	"os"

	"github.com/kazeyukiro/3m-ui/backend/internal/acme"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
)

// writePanelInfo prints the panel's effective listener configuration for the
// SSH management menu. The menu cannot parse the SQLite panel_settings table
// on its own, and reading config.yaml alone is misleading when panel HTTPS is
// enabled: the HTTPS/HTTP listeners then come from panel_ssl, not server.port.
//
// Output is line-oriented key=value so POSIX sh can read it without jq.
func writePanelInfo(w io.Writer, configPath string) error {
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	ssl := acme.DefaultSettings()
	if cfg.Database.Path != "" {
		db, openErr := database.OpenReadOnly(cfg.Database.Path)
		if openErr == nil {
			if loaded, loadErr := acme.LoadSettings(db); loadErr == nil {
				ssl = loaded
			}
			if sqlDB, sqlErr := db.DB(); sqlErr == nil {
				_ = sqlDB.Close()
			}
		}
	}
	fmt.Fprintf(w, "port=%d\n", cfg.Server.Port)
	fmt.Fprintf(w, "listen=%s\n", cfg.Server.Listen)
	fmt.Fprintf(w, "ssl_enabled=%t\n", ssl.Enabled)
	fmt.Fprintf(w, "listen_http=%s\n", ssl.ListenHTTP)
	fmt.Fprintf(w, "listen_tls=%s\n", ssl.ListenTLS)
	fmt.Fprintf(w, "domain=%s\n", ssl.Domain)
	return nil
}

func runPanelInfo(configPath string) error {
	return writePanelInfo(os.Stdout, configPath)
}
