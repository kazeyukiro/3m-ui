package cluster

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/kazeyukiro/3m-ui/backend/internal/safego"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/netutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"gorm.io/gorm"
)

type Service struct {
	db         *gorm.DB
	httpClient *http.Client
}

func NewService(db *gorm.DB) *Service {
	return &Service{
		db:         db,
		httpClient: netutil.NewSafeHTTPClient(12 * time.Second),
	}
}

type CreateInput struct {
	Name     string `json:"name" binding:"required"`
	BaseURL  string `json:"base_url" binding:"required"`
	APIToken string `json:"api_token"`
	Enabled  *bool  `json:"enabled"`
	Remark   string `json:"remark"`
}

type UpdateInput struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	APIToken  string `json:"api_token"`
	Enabled   *bool  `json:"enabled"`
	Remark    string `json:"remark"`
	KeepToken bool   `json:"keep_token"`
}

func (s *Service) List() ([]models.RemoteServer, error) {
	var rows []models.RemoteServer
	if err := s.db.Order("id desc").Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].APITokenSet = rows[i].APIToken != ""
		rows[i].APIToken = ""
	}
	return rows, nil
}

func (s *Service) Create(in CreateInput) (*models.RemoteServer, error) {
	name := strings.TrimSpace(in.Name)
	base, err := normalizeBaseURL(in.BaseURL)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if err := validateAPIToken(in.APIToken); err != nil {
		return nil, err
	}
	encryptedToken, err := encryptAPIToken(in.APIToken)
	if err != nil {
		return nil, err
	}
	row := &models.RemoteServer{
		Name:     name,
		BaseURL:  base,
		APIToken: encryptedToken,
		Enabled:  enabled,
		Remark:   strings.TrimSpace(in.Remark),
	}
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return sanitize(row), nil
}

// validateAPIToken checks that a non-empty api_token looks like a JWT issued
// by the remote panel's auth/login endpoint. Empty tokens are allowed
// (health-check-only mode does not require a token). Returns an error
// describing the expected format when the token is present but malformed —
// opaque access tokens are rejected at runtime by the remote panel's
// RequireAuth middleware, so catching them at save time gives the operator a
// clear, actionable message instead of a confusing 401 on first use.
func validateAPIToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	if !strings.HasPrefix(token, "ey") {
		return fmt.Errorf("api_token must be a JWT obtained from POST /api/v1/auth/login on the remote panel")
	}
	if len(strings.Split(token, ".")) != 3 {
		return fmt.Errorf("api_token must be a JWT obtained from POST /api/v1/auth/login on the remote panel")
	}
	return nil
}

func (s *Service) Update(id uint, in UpdateInput) (*models.RemoteServer, error) {
	var row models.RemoteServer
	if err := s.db.First(&row, id).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) != "" {
		row.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.BaseURL) != "" {
		base, err := normalizeBaseURL(in.BaseURL)
		if err != nil {
			return nil, err
		}
		row.BaseURL = base
	}
	if !in.KeepToken && strings.TrimSpace(in.APIToken) != "" {
		if err := validateAPIToken(in.APIToken); err != nil {
			return nil, err
		}
		encryptedToken, err := encryptAPIToken(in.APIToken)
		if err != nil {
			return nil, err
		}
		row.APIToken = encryptedToken
	}
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	row.Remark = strings.TrimSpace(in.Remark)
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return sanitize(&row), nil
}

// Delete removes a remote server together with its node mirrors and every
// user binding that pointed at them. Without the cascade the mirrors survive
// and keep feeding subscriptions, so a deleted remote would keep serving
// proxies that nobody manages any more.
func (s *Service) Delete(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var mirrors []models.RemoteNodeMirror
		if err := tx.Select("id").Where("remote_server_id = ?", id).Find(&mirrors).Error; err != nil {
			return err
		}
		if len(mirrors) > 0 {
			ids := make([]uint, 0, len(mirrors))
			for _, m := range mirrors {
				ids = append(ids, m.ID)
			}
			if err := tx.Where("remote_node_mirror_id IN ?", ids).Delete(&models.ProxyUserRemoteNode{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("remote_server_id = ?", id).Delete(&models.RemoteNodeMirror{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.RemoteServer{}, id).Error
	})
}

func (s *Service) HealthCheck(id uint) (*models.RemoteServer, error) {
	var row models.RemoteServer
	if err := s.db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return s.runHealth(&row)
}

func (s *Service) HealthCheckAll() ([]models.RemoteServer, error) {
	var rows []models.RemoteServer
	if err := s.db.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return nil, err
	}
	// Parallelize health checks: each remote has its own 12s HTTP timeout, so a
	// sequential scan of N servers can block for up to N*12s. Each goroutine
	// calls runHealth on a distinct row (distinct &rows[i]) and persists its
	// own result via s.db.Save, which is goroutine-safe at the pool level. A
	// mutex guards the shared output slice.
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = make([]models.RemoteServer, 0, len(rows))
	)
	for i := range rows {
		wg.Add(1)
		go func(row *models.RemoteServer) {
			defer wg.Done()
			defer safego.Recover("cluster health-check")
			r, err := s.runHealth(row)
			if err != nil || r == nil {
				return
			}
			mu.Lock()
			out = append(out, *r)
			mu.Unlock()
		}(&rows[i])
	}
	wg.Wait()
	var disabled []models.RemoteServer
	_ = s.db.Where("enabled = ?", false).Find(&disabled).Error
	for i := range disabled {
		out = append(out, *sanitize(&disabled[i]))
	}
	return out, nil
}

func (s *Service) runHealth(row *models.RemoteServer) (*models.RemoteServer, error) {
	target := strings.TrimRight(row.BaseURL, "/") + "/api/v1/health"
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if row.APIToken != "" {
		apiToken, err := decryptAPIToken(row.APIToken)
		if err != nil {
			row.LastStatus = "error"
			row.LastError = "stored API token could not be decrypted"
			now := time.Now().UTC()
			row.LastCheckAt = &now
			_ = s.db.Save(row).Error
			return sanitize(row), nil
		}
		// The api_token must be a valid JWT obtained from POST /api/v1/auth/login
		// on the remote panel. Opaque access tokens are NOT accepted by RequireAuth.
		req.Header.Set("Authorization", "Bearer "+apiToken)
	}
	now := time.Now().UTC()
	row.LastCheckAt = &now
	resp, err := s.httpClient.Do(req)
	if err != nil {
		row.LastStatus = "down"
		row.LastError = truncateErr(err.Error())
		if saveErr := s.db.Save(row).Error; saveErr != nil {
			// The health-check itself already failed; persisting the failure
			// status is best-effort. Log so a misconfigured DB doesn't silently
			// mask a down remote from the operator's view in the panel.
			log.Printf("cluster: health check save failed for remote %d: %v", row.ID, saveErr)
		}
		return sanitize(row), nil
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		row.LastStatus = "up"
		row.LastError = ""
	} else {
		row.LastStatus = "error"
		row.LastError = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	if saveErr := s.db.Save(row).Error; saveErr != nil {
		return nil, fmt.Errorf("health check result could not be saved: %w", saveErr)
	}
	return sanitize(row), nil
}

func (s *Service) FetchRemoteNodes(id uint) (json.RawMessage, error) {
	status, raw, err := s.ProxyRemote(id, http.MethodGet, "/api/v1/nodes", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("remote HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	return json.RawMessage(raw), nil
}

func (s *Service) FetchDashboard(id uint) (json.RawMessage, error) {
	status, raw, err := s.ProxyRemote(id, http.MethodGet, "/api/v1/dashboard", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("remote HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	return json.RawMessage(raw), nil
}

func (s *Service) FetchUsers(id uint) (json.RawMessage, error) {
	status, raw, err := s.ProxyRemote(id, http.MethodGet, "/api/v1/users", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("remote HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	return json.RawMessage(raw), nil
}

func (s *Service) RestartCore(id uint) (json.RawMessage, error) {
	status, raw, err := s.ProxyRemote(id, http.MethodPost, "/api/v1/mihomo/restart", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("remote HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	if len(raw) == 0 {
		return json.RawMessage(`{"status":"ok"}`), nil
	}
	return json.RawMessage(raw), nil
}

func (s *Service) StartCore(id uint) (json.RawMessage, error) {
	status, raw, err := s.ProxyRemote(id, http.MethodPost, "/api/v1/mihomo/start", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("remote HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	if len(raw) == 0 {
		return json.RawMessage(`{"status":"ok"}`), nil
	}
	return json.RawMessage(raw), nil
}

func (s *Service) StopCore(id uint) (json.RawMessage, error) {
	status, raw, err := s.ProxyRemote(id, http.MethodPost, "/api/v1/mihomo/stop", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("remote HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	if len(raw) == 0 {
		return json.RawMessage(`{"status":"ok"}`), nil
	}
	return json.RawMessage(raw), nil
}

func (s *Service) ProxyRemote(id uint, method, path string, body []byte) (int, []byte, error) {
	var row models.RemoteServer
	if err := s.db.First(&row, id).Error; err != nil {
		return 0, nil, err
	}
	if !row.Enabled {
		return 0, nil, fmt.Errorf("remote server is disabled")
	}
	path, err := sanitizeProxyPath(path)
	if err != nil {
		return 0, nil, err
	}
	full := strings.TrimRight(row.BaseURL, "/") + path
	var rdr io.Reader
	if len(body) > 0 {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, full, rdr)
	if err != nil {
		return 0, nil, err
	}
	if row.APIToken != "" {
		apiToken, err := decryptAPIToken(row.APIToken)
		if err != nil {
			return 0, nil, fmt.Errorf("stored API token could not be decrypted")
		}
		// The api_token must be a valid JWT obtained from POST /api/v1/auth/login
		// on the remote panel. Opaque access tokens are NOT accepted by RequireAuth.
		req.Header.Set("Authorization", "Bearer "+apiToken)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		detail := strings.TrimSpace(string(raw))
		if len(detail) > 300 {
			detail = detail[:300]
		}
		hint := "remote rejected the API token (HTTP %d). Use a JWT from POST /api/v1/auth/login on the remote panel, or Cluster → Login to refresh the token"
		if detail != "" {
			return resp.StatusCode, raw, fmt.Errorf(hint+": %s", resp.StatusCode, detail)
		}
		return resp.StatusCode, raw, fmt.Errorf(hint, resp.StatusCode)
	}
	return resp.StatusCode, raw, nil
}

// LoginRemote authenticates against the remote panel and stores the JWT as api_token.
func (s *Service) LoginRemote(id uint, username, password string) (*models.RemoteServer, error) {
	username = strings.TrimSpace(username)
	password = strings.TrimSpace(password)
	if username == "" || password == "" {
		return nil, fmt.Errorf("username and password are required")
	}
	var row models.RemoteServer
	if err := s.db.First(&row, id).Error; err != nil {
		return nil, err
	}
	target := strings.TrimRight(row.BaseURL, "/") + "/api/v1/auth/login"
	payload, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("remote login failed: %s", msg)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || strings.TrimSpace(out.Token) == "" {
		// Some panels nest token under data
		var wrap map[string]interface{}
		if json.Unmarshal(raw, &wrap) == nil {
			if tok, ok := wrap["token"].(string); ok {
				out.Token = tok
			} else if data, ok := wrap["data"].(map[string]interface{}); ok {
				if tok, ok := data["token"].(string); ok {
					out.Token = tok
				}
			}
		}
	}
	if strings.TrimSpace(out.Token) == "" {
		return nil, fmt.Errorf("remote login response missing token")
	}
	if err := validateAPIToken(out.Token); err != nil {
		return nil, err
	}
	encryptedToken, err := encryptAPIToken(out.Token)
	if err != nil {
		return nil, err
	}
	row.APIToken = encryptedToken
	row.LastError = ""
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return sanitize(&row), nil
}

const encryptedAPITokenPrefix = "enc:v1:"

// encryptAPIToken seals the remote panel JWT with the panel's credential key so
// a leaked database file does not directly expose usable remote sessions.
func encryptAPIToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	encrypted, err := security.Encrypt(token)
	if err != nil {
		return "", fmt.Errorf("encrypt api_token: %w", err)
	}
	return encryptedAPITokenPrefix + encrypted, nil
}

// decryptAPIToken accepts both the encrypted format and legacy plaintext rows
// written before encryption was introduced.
func decryptAPIToken(stored string) (string, error) {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return "", nil
	}
	if !strings.HasPrefix(stored, encryptedAPITokenPrefix) {
		return stored, nil
	}
	plain, err := security.Decrypt(strings.TrimPrefix(stored, encryptedAPITokenPrefix))
	if err != nil {
		return "", fmt.Errorf("decrypt api_token: %w", err)
	}
	return plain, nil
}

// MigrateAPITokens encrypts legacy plaintext api_token rows in place. It is
// safe to call on every startup and is a no-op once all rows are encrypted.
func MigrateAPITokens(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	var rows []models.RemoteServer
	if err := db.Where("api_token <> ''").Find(&rows).Error; err != nil {
		return err
	}
	for i := range rows {
		if strings.HasPrefix(rows[i].APIToken, encryptedAPITokenPrefix) {
			continue
		}
		encrypted, err := encryptAPIToken(rows[i].APIToken)
		if err != nil {
			return err
		}
		if err := db.Model(&rows[i]).Update("api_token", encrypted).Error; err != nil {
			return err
		}
	}
	return nil
}

func sanitize(row *models.RemoteServer) *models.RemoteServer {
	if row == nil {
		return nil
	}
	row.APITokenSet = row.APIToken != ""
	row.APIToken = ""
	return row
}

func truncateErr(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 500 {
		return s[:500]
	}
	return s
}

func normalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("base_url is required")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid base_url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("base_url must use http or https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("base_url host is required")
	}
	if u.User != nil {
		return "", fmt.Errorf("base_url userinfo is not allowed")
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("base_url host is required")
	}
	if err := netutil.AssertHostAllowed(host); err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

var allowedPrefixes = []string{
	"/api/v1/health",
	"/api/v1/dashboard",
	"/api/v1/nodes",
	"/api/v1/listeners",
	"/api/v1/users",
	"/api/v1/mihomo",
	"/api/v1/system",
	"/api/v1/traffic",
}

func sanitizeProxyPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if strings.Contains(path, "..") || strings.Contains(path, "://") || strings.ContainsAny(path, " \t\r\n") {
		return "", fmt.Errorf("invalid path")
	}
	pathOnly := path
	if i := strings.IndexByte(path, '?'); i >= 0 {
		pathOnly = path[:i]
	}
	ok := false
	for _, p := range allowedPrefixes {
		if pathOnly == p || strings.HasPrefix(pathOnly, p+"/") {
			ok = true
			break
		}
	}
	if !ok {
		return "", fmt.Errorf("path not allowed for remote proxy")
	}
	return path, nil
}
