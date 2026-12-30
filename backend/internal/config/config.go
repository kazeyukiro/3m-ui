package config

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

const (
	DefaultJWTSecret     = "3m-ui-default-jwt-secret-key-change-it-in-production"
	DefaultCredentialKey = "3m-ui-default-credential-key-change-it-in-production"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	JWT      JWTConfig      `yaml:"jwt"`
	Security SecurityConfig `yaml:"security"`
	Mihomo   MihomoConfig   `yaml:"mihomo"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
	// Listen is the bind address for the panel HTTP server.
	// Empty / "0.0.0.0" / "::" → dual-stack friendly ":port" (Linux).
	// Use a concrete IPv4 or IPv6 to force a family (e.g. "127.0.0.1", "::1").
	Listen    string `yaml:"listen"`
	Mode      string `yaml:"mode"`
	PublicURL string `yaml:"public_url"`
	// SubPath is an optional public subscription prefix (e.g. "/sub"). Empty keeps
	// only the legacy "/api/v1/client/sub/:token" routes.
	SubPath string `yaml:"sub_path"`
	// WebPath is an optional panel UI/API path prefix (e.g. "/secret"). Empty = root.
	WebPath string `yaml:"web_path"`
	// SubPort serves subscription routes on a separate port when >0. 0 = same as panel.
	SubPort int `yaml:"sub_port"`
	// SubListen is the bind address for SubPort (empty = same as Listen / dual-stack).
	SubListen string `yaml:"sub_listen"`
}

type DatabaseConfig struct {
	Path string `yaml:"path"`
}

type JWTConfig struct {
	Secret string `yaml:"secret"`
}

type MihomoConfig struct {
	Binary string `yaml:"binary"`
	Config string `yaml:"config"`
}

// globalConfig holds the active configuration snapshot. Writers publish a
// brand-new *Config via atomic swap (copy-on-write) and readers obtain the
// current immutable snapshot through Current(), eliminating data races on
// live config updates.
var globalConfig atomic.Pointer[Config]

// Current returns the active configuration snapshot, or nil before load.
func Current() *Config {
	return globalConfig.Load()
}

// SetGlobalConfig atomically publishes cfg as the active configuration.
func SetGlobalConfig(cfg *Config) {
	globalConfig.Store(cfg)
}

// UpdateGlobalServer publishes a copy-on-write snapshot with updated server
// bind fields. Existing readers keep their previous immutable snapshot.
func UpdateGlobalServer(port int, listen string, publicURL string, setPublic bool) {
	for {
		old := globalConfig.Load()
		if old == nil {
			return
		}
		cp := *old
		cp.Server.Port = port
		cp.Server.Listen = listen
		if setPublic {
			cp.Server.PublicURL = publicURL
		}
		if globalConfig.CompareAndSwap(old, &cp) {
			return
		}
	}
}

func IsMihomoListenerProtocol(protocol string) bool {
	switch protocol {
	case "shadowsocks", "snell", "vmess", "vless", "trojan", "hysteria2", "hysteria2-realm", "tuic", "tuic-v4", "tuic-v5", "shadowquic", "anytls", "mieru", "sudoku", "trusttunnel", "naive", "tsubasa", "http", "socks", "mixed", "tunnel":
		return true
	default:
		return false
	}
}

func LoadConfig(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open config file: %w", err)
	}
	defer file.Close()

	var cfg Config
	decoder := yaml.NewDecoder(file)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("failed to decode config YAML: %w", err)
	}
	ApplyEnvOverrides(&cfg)
	if err := Validate(&cfg); err != nil {
		return nil, err
	}

	SetGlobalConfig(&cfg)
	return &cfg, nil
}

// ApplyEnvOverrides applies NAT-friendly environment overrides after YAML load.
// Supported:
//
//	THREE_M_UI_PORT / PANEL_PORT     → server.port
//	THREE_M_UI_LISTEN / PANEL_LISTEN → server.listen
//	THREE_M_UI_PUBLIC_URL / PUBLIC_URL → server.public_url
//	THREE_M_UI_SUB_PATH / SUB_PATH → server.sub_path
//	THREE_M_UI_SUB_PORT / SUB_PORT → server.sub_port
//	THREE_M_UI_WEB_PATH / WEB_PATH → server.web_path (panel base path prefix)
func ApplyEnvOverrides(cfg *Config) {
	if cfg == nil {
		return
	}
	for _, key := range []string{"THREE_M_UI_PORT", "PANEL_PORT"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			if p, err := strconv.Atoi(v); err == nil && p >= 1 && p <= 65535 {
				cfg.Server.Port = p
			}
			break
		}
	}
	for _, key := range []string{"THREE_M_UI_LISTEN", "PANEL_LISTEN"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			cfg.Server.Listen = v
			break
		}
	}
	for _, key := range []string{"THREE_M_UI_PUBLIC_URL", "PUBLIC_URL"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			cfg.Server.PublicURL = v
			break
		}
	}
	for _, key := range []string{"THREE_M_UI_SUB_PATH", "SUB_PATH"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			cfg.Server.SubPath = v
			break
		}
	}
	for _, key := range []string{"THREE_M_UI_SUB_PORT", "SUB_PORT"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 65535 {
				cfg.Server.SubPort = n
			}
			break
		}
	}
	for _, key := range []string{"THREE_M_UI_SUB_LISTEN", "SUB_LISTEN"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			cfg.Server.SubListen = v
			break
		}
	}
	for _, key := range []string{"THREE_M_UI_WEB_PATH", "WEB_PATH"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			cfg.Server.WebPath = v
			break
		}
	}
	cfg.Server.SubPath = NormalizeSubPath(cfg.Server.SubPath)
	cfg.Server.WebPath = NormalizeWebPath(cfg.Server.WebPath)
}

// NormalizeSubPath returns a leading-slash path without trailing slash, or "".
func NormalizeWebPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

func NormalizeSubPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

// BuiltinSubPath reports aliases already served on both HTTP engines.
func BuiltinSubPath(prefix string) bool {
	switch prefix {
	case "", "/sub", "/api/client/sub", "/api/v1/client/sub":
		return true
	}
	return false
}

func ValidateSubPath(server ServerConfig) error {
	p := NormalizeSubPath(server.SubPath)
	if p == "" {
		return nil
	}
	if path.Clean(p) != p || strings.ContainsAny(p, ":*?#%\\ \t\r\n") {
		return fmt.Errorf("server.sub_path must be a literal URL path without wildcards or dot segments")
	}
	if wp := NormalizeWebPath(server.WebPath); wp != "" && (p == wp || strings.HasPrefix(p, wp+"/")) {
		return fmt.Errorf("server.sub_path overlaps server.web_path")
	}
	if BuiltinSubPath(p) {
		return nil
	}
	for _, reserved := range []string{"/api", "/sub", "/json", "/clash", "/v2ray", "/shadowrocket"} {
		if p == reserved || strings.HasPrefix(p, reserved+"/") {
			return fmt.Errorf("server.sub_path %q conflicts with a reserved route", p)
		}
	}
	return nil
}

// SubscriptionBasePath is the path prefix used in public subscription URLs.
// Prefer SubPath when set; otherwise the legacy API path.
func SubscriptionBasePath(cfg *Config) string {
	if cfg != nil {
		if p := NormalizeSubPath(cfg.Server.SubPath); p != "" {
			return p
		}
	}
	return "/api/v1/client/sub"
}

// ConfigPath returns the active config file path (env or common defaults).
func ConfigPath() string {
	if value := strings.TrimSpace(os.Getenv("THREE_M_UI_CONFIG")); value != "" {
		return value
	}
	for _, candidate := range []string{"/etc/3m-ui/config.yaml", "config/config.yaml", "backend/config/config.yaml"} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return DefaultConfigPath
}

// UpdateServerFile writes server.port / listen / public_url into the YAML config
// on disk. publicURL is written when setPublic is true (including empty to clear).
func UpdateServerFile(path string, port int, listen, publicURL string, setPublic bool) error {
	if path == "" {
		path = ConfigPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	var root map[string]interface{}
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	if root == nil {
		root = map[string]interface{}{}
	}
	server, _ := root["server"].(map[string]interface{})
	if server == nil {
		server = map[string]interface{}{}
	}
	if port >= 1 && port <= 65535 {
		server["port"] = port
	}
	if listen != "" {
		server["listen"] = listen
	}
	if setPublic {
		if publicURL == "" {
			delete(server, "public_url")
		} else {
			server["public_url"] = publicURL
		}
	}
	root["server"] = server
	out, err := yaml.Marshal(root)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Validate rejects insecure placeholder secrets and malformed server settings
// before they can be used to authenticate or encrypt stored credentials.
func Validate(cfg *Config) error {
	if cfg == nil {
		return fmt.Errorf("configuration is nil")
	}
	if err := ValidateSubPath(cfg.Server); err != nil {
		return err
	}
	if cfg.Server.SubPort < 0 || cfg.Server.SubPort > 65535 {
		return fmt.Errorf("server.sub_port must be between 0 and 65535")
	}
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535")
	}
	if address := strings.TrimSpace(os.Getenv("THREE_M_UI_MIHOMO_CONTROLLER")); address != "" {
		host, portText, err := net.SplitHostPort(address)
		port, portErr := strconv.Atoi(portText)
		ip := net.ParseIP(host)
		if err != nil || portErr != nil || port < 1 || port > 65535 || ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("THREE_M_UI_MIHOMO_CONTROLLER must be a loopback IP and port")
		}
	}
	if strings.TrimSpace(cfg.Database.Path) == "" {
		return fmt.Errorf("database.path is required")
	}
	if secret := strings.TrimSpace(cfg.JWT.Secret); secret == "" || secret == DefaultJWTSecret {
		return fmt.Errorf("jwt.secret must be set to a unique secret; the default placeholder is not allowed")
	} else if len([]byte(secret)) < 32 {
		return fmt.Errorf("jwt.secret must be at least 32 bytes")
	}
	if key := strings.TrimSpace(cfg.Security.CredentialKey); key == "" || key == DefaultCredentialKey {
		return fmt.Errorf("security.credential_key must be set to a unique secret; the default placeholder is not allowed")
	} else if len([]byte(key)) < 32 {
		return fmt.Errorf("security.credential_key must be at least 32 bytes")
	}
	return nil
}

type SecurityConfig struct {
	CredentialKey string   `yaml:"credential_key"`
	CORSOrigins   []string `yaml:"cors_origins"`
}

// requestScheme picks the external scheme from the request, honouring the
// first value of X-Forwarded-Proto when a reverse proxy terminates TLS.
func requestScheme(req *http.Request) string {
	if req == nil {
		return "http"
	}
	if req.TLS != nil {
		return "https"
	}
	if proto := strings.TrimSpace(req.Header.Get("X-Forwarded-Proto")); proto != "" {
		if i := strings.IndexByte(proto, ','); i >= 0 {
			proto = proto[:i]
		}
		proto = strings.ToLower(strings.TrimSpace(proto))
		if proto == "http" || proto == "https" {
			return proto
		}
	}
	return "http"
}

func sameHostName(a, b string) bool {
	a = strings.Trim(strings.TrimSpace(a), "[]")
	b = strings.Trim(strings.TrimSpace(b), "[]")
	return a != "" && strings.EqualFold(a, b)
}

// NormalizePublicURL turns an operator-supplied public base URL into a
// canonical scheme://host[:port][/path] string.
//
// It accepts a bare host or host:port (common when the panel is opened as
// domain:port and the operator only types the domain) and infers the missing
// scheme from the request. When the URL has no explicit port and targets the
// same host the browser used, the request port is kept so links generated for
// domain:port deployments stay reachable instead of silently dropping the
// port. An explicit port or a different public host is left untouched.
func NormalizePublicURL(raw string, req *http.Request) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("public_url must not contain whitespace")
	}
	scheme := requestScheme(req)
	candidate := raw
	if !strings.Contains(candidate, "://") {
		candidate = scheme + "://" + candidate
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("invalid public_url %q", raw)
	}
	uScheme := strings.ToLower(u.Scheme)
	if uScheme != "http" && uScheme != "https" {
		return "", fmt.Errorf("public_url scheme must be http or https")
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" && req != nil {
		if reqHost, reqPort, splitErr := net.SplitHostPort(strings.TrimSpace(req.Host)); splitErr == nil &&
			reqPort != "" && sameHostName(reqHost, host) {
			port = reqPort
		}
	}
	if port != "" {
		if p, convErr := strconv.Atoi(port); convErr != nil || p < 1 || p > 65535 {
			return "", fmt.Errorf("invalid port in public_url %q", raw)
		}
	}
	authority := host
	if strings.Contains(host, ":") {
		authority = "[" + host + "]"
	}
	if port != "" {
		authority = net.JoinHostPort(host, port)
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	return uScheme + "://" + authority + path, nil
}

// PublicBaseURL resolves the externally reachable base URL used for
// subscription links, OAuth callbacks and generated client links.
//
// Precedence: PUBLIC_URL env → server.public_url → request host (with the
// request scheme). The configured value is normalized so legacy or hand-edited
// configs such as "example.com" or "example.com:8443" never yield scheme-less
// links, and domain-only values inherit the port the panel is accessed on.
func PublicBaseURL(cfg *Config, req *http.Request) string {
	raw := strings.TrimSpace(os.Getenv("PUBLIC_URL"))
	if raw == "" && cfg != nil {
		raw = strings.TrimSpace(cfg.Server.PublicURL)
	}
	if raw == "" {
		if req != nil && strings.TrimSpace(req.Host) != "" {
			return requestScheme(req) + "://" + strings.TrimSpace(req.Host)
		}
		return "http://127.0.0.1:8080"
	}
	if normalized, err := NormalizePublicURL(raw, req); err == nil && normalized != "" {
		return normalized
	}
	// Never emit a scheme-less URL even when an old config value is malformed.
	if !strings.Contains(raw, "://") {
		raw = requestScheme(req) + "://" + raw
	}
	return strings.TrimRight(raw, "/")
}

// GetSubscriptionURL builds a public subscription link without service dependencies.
func GetSubscriptionURL(cfg *Config, req *http.Request, token string, target string) string {
	base := PublicBaseURL(cfg, req)
	pathToken := url.PathEscape(token)
	subBase := SubscriptionBasePath(cfg)
	// When SubPort is set and PublicURL does not already include a non-panel port,
	// leave host as PublicURL; operators should set PublicURL to the subscription
	// entrypoint they want clients to use (recommended).
	if target == "" {
		return fmt.Sprintf("%s%s/%s", base, subBase, pathToken)
	}
	return fmt.Sprintf("%s%s/%s?target=%s", base, subBase, pathToken, url.QueryEscape(strings.ToLower(strings.TrimSpace(target))))
}

// ClearListenInFile removes the server.listen key from the YAML config so
// the panel rebinds to ":port" (dual-stack) on next boot. Used by the
// `reset-config` CLI subcommand for SSH rescue scenarios where an operator
// accidentally bound the panel to 127.0.0.1 or an unreachable address.
//
// Unlike UpdateServerFile (which skips empty listen), this function deletes
// the key entirely — YAML serializes the absence as "no listen field",
// which the panel loader interprets as the default ":port".
func ClearListenInFile(path string) error {
	if path == "" {
		path = ConfigPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	var root map[string]interface{}
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	server, _ := root["server"].(map[string]interface{})
	if server == nil {
		return nil // nothing to clear
	}
	if _, ok := server["listen"]; !ok {
		return nil // already absent
	}
	delete(server, "listen")
	root["server"] = server
	out, err := yaml.Marshal(root)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ClearPublicURLInFile removes the server.public_url key from the YAML
// config. Used by `reset-config --public` to drop a stale subscription
// host without touching other panel settings.
func ClearPublicURLInFile(path string) error {
	if path == "" {
		path = ConfigPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	var root map[string]interface{}
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	server, _ := root["server"].(map[string]interface{})
	if server == nil {
		return nil
	}
	if _, ok := server["public_url"]; !ok {
		return nil
	}
	delete(server, "public_url")
	root["server"] = server
	out, err := yaml.Marshal(root)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
