package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/buildinfo"
	"github.com/kazeyukiro/3m-ui/backend/internal/logclean"
	"github.com/kazeyukiro/3m-ui/backend/internal/panellog"
	"github.com/kazeyukiro/3m-ui/backend/internal/safego"
	"gorm.io/gorm"
)

const maxRestoreDatabaseBytes = 128 << 20

// maxRestoreUploadBytes leaves room for multipart boundaries and part headers
// around a maximum-sized database upload.
const maxRestoreUploadBytes = maxRestoreDatabaseBytes + 4<<20

func uploadTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

var (
	restartReqMu   sync.Mutex
	restartRequest func()
)

// SetRestartRequest registers the application's graceful-restart hook. In
// production it signals the panel HTTP server to shut down cleanly; without a
// hook (tests) the request is only logged.
func SetRestartRequest(fn func()) {
	restartReqMu.Lock()
	restartRequest = fn
	restartReqMu.Unlock()
}

func requestPanelRestart() {
	restartReqMu.Lock()
	fn := restartRequest
	restartReqMu.Unlock()
	if fn != nil {
		fn()
		return
	}
	log.Printf("[INFO] panel restart requested (no restart hook registered)")
}

type Handler struct {
	svc        *Service
	db         *gorm.DB
	dbPath     string
	mihomoCfg  string
	deleteWARP func(*gorm.DB) error
	logCleaner *logclean.Manager
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, deleteWARP: DeleteWARPAccount}
}

func (h *Handler) WithWARPDelete(deleteAccount func(*gorm.DB) error) *Handler {
	h.deleteWARP = deleteAccount
	return h
}

func (h *Handler) WithBackupPaths(dbPath, mihomoConfig string) *Handler {
	h.dbPath = dbPath
	h.mihomoCfg = mihomoConfig
	return h
}

func (h *Handler) WithDB(db *gorm.DB) *Handler {
	h.db = db
	return h
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/status", h.GetSystemStatus)
	rg.GET("/backup", h.ExportBackup)
	rg.GET("/backups", h.ListLocalBackups)
	rg.DELETE("/backups/:name", h.DeleteLocalBackup)
	rg.POST("/backups/cleanup", h.CleanupLocalBackups)
	rg.POST("/backup/restore-db", h.RestoreDatabase)
	rg.GET("/backup/restore-status", h.RestoreStatus)
	h.RegisterMigrationRoutes(rg)
	rg.POST("/templates/reverse-proxy", h.ReverseProxy)
	rg.POST("/templates/acme", h.ACME)
	rg.POST("/geofiles/update", h.UpdateGeoFiles)
	rg.POST("/templates/warp", h.WARP)
	rg.POST("/templates/warp/register", h.WARPRegister)
	rg.GET("/warp", h.WARPGet)
	rg.POST("/warp", h.WARPCreate)
	rg.DELETE("/warp", h.WARPDelete)
	rg.POST("/restart", h.RestartPanel)
	rg.GET("/update-info", h.UpdateInfo)
	rg.POST("/update", h.RunUpdate)
	rg.GET("/panel-logs", h.GetPanelLogs)
	rg.GET("/logs/cleanup", h.GetLogCleanup)
	rg.PUT("/logs/cleanup", h.UpdateLogCleanup)
	rg.POST("/logs/clear", h.ClearLogs)
}

func (h *Handler) GetSystemStatus(c *gin.Context) {
	stats := h.svc.GetStatus()
	c.JSON(http.StatusOK, stats)
}

// WARP returns a Mihomo WireGuard fragment for Cloudflare WARP (v1.3.6).
func (h *Handler) WARP(c *gin.Context) {
	var body struct {
		PrivateKey string `json:"private_key"`
		Address    string `json:"address"`
		IPv6       string `json:"ipv6"`
		Reserved   string `json:"reserved"`
	}
	_ = c.ShouldBindJSON(&body)
	ipv4, ipv6 := body.Address, body.IPv6
	if i := strings.IndexByte(ipv4, ','); i >= 0 {
		if ipv6 == "" {
			ipv6 = strings.TrimSpace(ipv4[i+1:])
		}
		ipv4 = strings.TrimSpace(ipv4[:i])
	}
	reserved := decodeWARPClientID(body.Reserved)
	yaml, err := WARPTemplate(body.PrivateKey, ipv4, ipv6, reserved)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"yaml": yaml})
}

func (h *Handler) WARPRegister(c *gin.Context) {
	res, err := RegisterWARP()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	// Persist account by default so server egress can inject WARP.
	if h.db != nil && c.Query("nosave") != "1" {
		if acc := AccountFromRegister(res); acc != nil && strings.TrimSpace(acc.PrivateKey) != "" {
			if err := SaveWARPAccount(h.db, acc); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "save WARP account: " + err.Error()})
				return
			}
		}
	}
	mode := strings.TrimSpace(c.Query("mode"))
	switch mode {
	case "", "wireguard":
		c.JSON(http.StatusOK, gin.H{
			"yaml":        res.YAML,
			"masque_yaml": res.MasqueYAML,
			"address":     res.Address,
			"ipv6":        res.IPv6,
			"reserved":    res.Reserved,
		})
	case "masque":
		c.JSON(http.StatusOK, gin.H{
			"yaml":    res.MasqueYAML,
			"address": res.Address,
			"ipv6":    res.IPv6,
		})
	case "both":
		c.JSON(http.StatusOK, res)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid mode %q: must be wireguard, masque, or both", mode)})
	}
}

// RestartPanel triggers a graceful panel restart. The handler responds 200
// first, then os.Exit(0) after a short delay so systemd's Restart=always
// brings the panel back. This is the same pattern used by RestoreDatabase.
func (h *Handler) RestartPanel(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"message": "Panel is restarting now. This page will auto-reload when it is back.",
	})
	go func() {
		defer safego.Recover("panel restart request")
		time.Sleep(500 * time.Millisecond)
		log.Printf("[INFO] Panel restart requested via web UI. Shutting down gracefully.")
		requestPanelRestart()
	}()
}

// UpdateInfo offers an upgrade within the installed channel. Crossing
// channels requires an explicit choice from the administrator.
func (h *Handler) UpdateInfo(c *gin.Context) {
	current := buildinfo.Summary()
	binPath, _ := os.Executable()
	currentChannel := installedChannel(filepath.Dir(binPath), current)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	// Query BOTH the stable latest release AND the pre tag simultaneously.
	fetchRelease := func(url string) (*releaseInfo, error) {
		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		var r releaseInfo
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			return nil, err
		}
		return &r, nil
	}

	stableCh := make(chan *releaseInfo, 1)
	preCh := make(chan *releaseInfo, 1)
	stableErrCh := make(chan error, 1)
	preErrCh := make(chan error, 1)

	go func() {
		defer safego.Recover("update info stable")
		r, err := fetchRelease("https://api.github.com/repos/kazeyukiro/3m-ui/releases/latest")
		if err != nil {
			stableErrCh <- err
			return
		}
		stableCh <- r
	}()
	go func() {
		defer safego.Recover("update info pre")
		r, err := fetchRelease("https://api.github.com/repos/kazeyukiro/3m-ui/releases/tags/pre")
		if err != nil {
			preErrCh <- err
			return
		}
		preCh <- r
	}()

	var stable, pre *releaseInfo
	var stableErr, preErr error
	for i := 0; i < 2; i++ {
		select {
		case r := <-stableCh:
			stable = r
		case e := <-stableErrCh:
			stableErr = e
		case r := <-preCh:
			pre = r
		case e := <-preErrCh:
			preErr = e
		case <-ctx.Done():
			stableErr = fmt.Errorf("timeout")
			preErr = fmt.Errorf("timeout")
			break
		}
	}

	c.JSON(http.StatusOK, updateSummary(current, currentChannel, stable, pre, stableErr, preErr))
}

// startDetachedUpdate launches update.sh outside the panel service cgroup so
// "systemctl stop 3m-ui" does not kill the updater before it can start again.
func startDetachedUpdate(updateScript string, args []string, env []string) error {
	if _, err := exec.LookPath("systemd-run"); err == nil {
		unit := fmt.Sprintf("3m-ui-update-%d", time.Now().UnixNano())
		sr := []string{
			"--no-block",
			"--collect",
			"--unit=" + unit,
			"--description=3m-ui panel self-update",
		}
		for _, e := range env {
			if e == "" {
				continue
			}
			// Only pass through relevant vars (avoid huge Environ() blow-up of secrets if any).
			if strings.HasPrefix(e, "THREE_M_UI_") || strings.HasPrefix(e, "PATH=") ||
				strings.HasPrefix(e, "HOME=") || strings.HasPrefix(e, "LANG=") {
				sr = append(sr, "--setenv="+e)
			}
		}
		sr = append(sr, updateScript)
		sr = append(sr, args...)
		out, err := exec.Command("systemd-run", sr...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemd-run: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		log.Printf("system update: scheduled via systemd-run unit %s", unit)
		return nil
	}

	cmd := exec.Command(updateScript, args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Detach so the panel process exiting does not wait on / reap in a way that
	// confuses the child on non-systemd hosts.
	_ = cmd.Process.Release()
	log.Printf("system update: started via setsid (no systemd-run)")
	return nil
}

func (h *Handler) RunUpdate(c *gin.Context) {
	var body struct {
		Channel string `json:"channel"`
	}
	if c.Request.ContentLength != 0 && c.ShouldBindJSON(&body) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid update request"})
		return
	}
	binPath, _ := os.Executable()
	baseDir := filepath.Dir(binPath)
	channel := strings.TrimSpace(body.Channel)
	if channel == "" {
		channel = installedChannel(baseDir, buildinfo.Summary())
	} else if channel != "stable" && channel != "pre" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid update channel"})
		return
	}
	updateScript := filepath.Join(baseDir, "update.sh")

	if _, err := os.Stat(updateScript); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "update.sh not found at " + updateScript + ". Update via SSH: 3m-ui update",
		})
		return
	}

	// Build the command. update.sh accepts a positional argument for the
	// version tag. "pre" selects the pre channel; no arg = latest stable.
	args := []string{}
	env := append(os.Environ(), "THREE_M_UI_UPDATE_SILENT=1")
	if channel == "pre" {
		args = append(args, "pre")
		env = append(env, "THREE_M_UI_CHANNEL=pre")
	} else if channel == "stable" {
		env = append(env, "THREE_M_UI_CHANNEL=stable")
	}

	// Must not remain in the 3m-ui.service cgroup: install.sh stops the service,
	// and systemd would kill this updater mid-flight. Prefer a transient systemd
	// unit; fall back to setsid + process release.
	env = append(env, "THREE_M_UI_UPDATE_ESCAPED=1")
	if err := startDetachedUpdate(updateScript, args, env); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to start update: " + err.Error(),
		})
		return
	}

	msg := "Update started outside the panel process. The service will stop, upgrade, then start again automatically. This page will auto-reload."
	if channel == "pre" {
		msg = "The panel will download the latest pre build and restart."
	} else if channel == "stable" {
		msg = "The panel will download the latest stable release and restart."
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"channel": channel,
		"message": msg,
	})
}

func (h *Handler) ExportBackup(c *gin.Context) {
	name := fmt.Sprintf("3m-ui-backup-%s.zip", time.Now().UTC().Format("20060102-150405"))
	file, err := writeBackupFile(BackupPaths{h.dbPath, h.mihomoCfg}, filepath.Dir(h.dbPath))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer os.Remove(file)
	c.Header("Content-Type", "application/zip")
	c.FileAttachment(file, name)
}

func (h *Handler) RestoreStatus(c *gin.Context) {
	status, err := latestRestore(h.dbPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, status)
}

func (h *Handler) RestoreDatabase(c *gin.Context) {
	if h.dbPath == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database path is not configured"})
		return
	}
	// Stream the multipart "database" part directly into queueRestore, which
	// copies it to a disk temp file under the database directory with a hard
	// 128 MiB cap. Nothing is buffered in RAM or spilled to /tmp tmpfs.
	// MaxBytesReader bounds the whole request, including parts that arrive
	// before the database file, so a client cannot stream an unbounded body.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRestoreUploadBytes)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		if uploadTooLarge(err) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "upload exceeds the restore size limit"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid upload (missing multipart boundary); refresh the page and retry"})
		return
	}
	var part interface {
		io.Reader
		io.Closer
	}
	for {
		p, nextErr := mr.NextPart()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			if uploadTooLarge(nextErr) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "upload exceeds the restore size limit"})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": "upload was empty or interrupted"})
			return
		}
		if p.FormName() == "database" {
			part = p
			break
		}
		_ = p.Close()
	}
	if part == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no database file selected"})
		return
	}
	defer part.Close()
	result, err := queueRestore(BackupPaths{h.dbPath, h.mihomoCfg}, part)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errInvalidBackup) {
			status = http.StatusBadRequest
		}
		if errors.Is(err, errRestorePending) {
			status = http.StatusConflict
		}
		if uploadTooLarge(err) {
			status = http.StatusRequestEntityTooLarge
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	log.Printf("Database restore %s queued for next startup", result.ID)

	resp := gin.H{
		"status": "queued", "restore_id": result.ID,
		"restart_required": true,
		"message":          "Backup validated and queued. Check restore status after the panel restarts.",
		"path":             filepath.Base(h.dbPath),
		"mihomo_config":    result.MihomoConfigPath,
	}
	if result.MihomoSkipped {
		resp["mihomo_config"] = "skipped (panel has no mihomo.config path)"
	}
	c.JSON(http.StatusAccepted, resp)
	c.Writer.Flush()
	go func() {
		defer safego.Recover("restore restart request")
		time.Sleep(500 * time.Millisecond) // let gin flush
		log.Printf("[WARNING] Panel shutting down gracefully to activate queued restore.")
		requestPanelRestart()
	}()
}

func (h *Handler) ReverseProxy(c *gin.Context) {
	var req struct {
		Kind     string `json:"kind"`
		Domain   string `json:"domain"`
		Upstream string `json:"upstream"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	out, err := ReverseProxyTemplate(req.Kind, req.Domain, req.Upstream)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"config": out})
}

func (h *Handler) ACME(c *gin.Context) {
	var req struct {
		Domain  string `json:"domain"`
		Email   string `json:"email"`
		Webroot string `json:"webroot"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Domain == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "domain is required"})
		return
	}
	cmd, err := ACMECommand(req.Domain, req.Email, req.Webroot)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"command": cmd})
}

// UpdateGeoFiles downloads MetaCubeX GeoIP/GeoSite databases next to the Mihomo config .
func (h *Handler) UpdateGeoFiles(c *gin.Context) {
	dir := filepath.Dir(h.mihomoCfg)
	if h.mihomoCfg == "" {
		dir = "/var/lib/3m-ui/mihomo"
	}
	result, err := UpdateGeoFiles(dir)
	if err != nil {
		log.Printf("system update-geofiles failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"dir": dir, "files": result})
}

func (h *Handler) backupDir() string {
	return backupsDirFromDB(h.dbPath)
}

func (h *Handler) ListLocalBackups(c *gin.Context) {
	items, total, err := listLocalBackups(h.backupDir())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total_bytes": total, "dir": h.backupDir()})
}

func (h *Handler) DeleteLocalBackup(c *gin.Context) {
	name := c.Param("name")
	if err := deleteLocalBackup(h.backupDir(), name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "deleted": name})
}

func (h *Handler) CleanupLocalBackups(c *gin.Context) {
	var body struct {
		Keep          int `json:"keep"`
		OlderThanDays int `json:"older_than_days"`
	}
	_ = c.ShouldBindJSON(&body)
	deleted, kept, freed, err := cleanupLocalBackups(h.backupDir(), body.Keep, body.OlderThanDays)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":            true,
		"deleted":       deleted,
		"deleted_count": len(deleted),
		"kept":          kept,
		"freed_bytes":   freed,
	})
}

func (h *Handler) WARPGet(c *gin.Context) {
	acc, err := GetWARPAccount(h.db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if acc == nil {
		c.JSON(http.StatusOK, WARPAccountView{Configured: false, ProxyName: WARPProxyName})
		return
	}
	c.JSON(http.StatusOK, acc.View())
}

func (h *Handler) WARPCreate(c *gin.Context) {
	res, err := RegisterWARP()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	acc := AccountFromRegister(res)
	if acc == nil || strings.TrimSpace(acc.PrivateKey) == "" {
		c.JSON(http.StatusBadGateway, gin.H{"error": "WARP registration returned incomplete account"})
		return
	}
	// Peer public key defaults to Cloudflare's shared key when the API omits peers.
	if err := SaveWARPAccount(h.db, acc); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	mode := strings.TrimSpace(c.Query("mode"))
	yamlOut := res.YAML
	if mode == "masque" && res.MasqueYAML != "" {
		yamlOut = res.MasqueYAML
	}
	c.JSON(http.StatusOK, gin.H{
		"account":     acc.View(),
		"yaml":        yamlOut,
		"masque_yaml": res.MasqueYAML,
		"proxy_name":  WARPProxyName,
	})
}

func (h *Handler) WARPDelete(c *gin.Context) {
	if err := h.deleteWARP(h.db); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, ErrWARPInUse) {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) GetPanelLogs(c *gin.Context) {
	lines := panellog.Lines()
	type logEntry struct {
		Timestamp string `json:"timestamp"`
		Level     string `json:"level"`
		Payload   string `json:"payload"`
	}
	out := make([]logEntry, 0, len(lines))
	for _, line := range lines {
		ts, payload := parsePanelLogLine(line)
		out = append(out, logEntry{
			Timestamp: ts.UTC().Format(time.RFC3339),
			Level:     panelLogLevel(payload),
			Payload:   payload,
		})
	}
	c.JSON(http.StatusOK, out)
}

func parsePanelLogLine(line string) (time.Time, string) {
	idx := strings.IndexByte(line, ' ')
	if idx < 20 {
		return time.Now(), line
	}
	ts, err := time.Parse(time.RFC3339, line[:idx])
	if err != nil {
		return time.Now(), line
	}
	return ts, strings.TrimSpace(line[idx+1:])
}

func panelLogLevel(payload string) string {
	u := strings.ToUpper(payload)
	switch {
	case strings.Contains(u, "ERROR"), strings.Contains(u, "FATAL"):
		return "error"
	case strings.Contains(u, "WARN"):
		return "warning"
	default:
		return "info"
	}
}
