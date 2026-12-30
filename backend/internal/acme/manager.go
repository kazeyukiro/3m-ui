package acme

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

const settingKey = "panel_ssl"

// Settings controls panel HTTPS via Let's Encrypt (acmez) or manual cert files.
type Settings struct {
	Enabled     bool   `json:"enabled"`
	Domain      string `json:"domain"`
	Email       string `json:"email"`
	CacheDir    string `json:"cache_dir"`
	CertFile    string `json:"cert_file"`   // optional manual cert (PEM)
	KeyFile     string `json:"key_file"`    // optional manual key (PEM)
	ListenHTTP  string `json:"listen_http"` // e.g. ":80" for ACME HTTP-01 + redirect
	ListenTLS   string `json:"listen_tls"`  // e.g. ":443"
	Challenge   string `json:"challenge,omitempty"`
	DNSProvider string `json:"dns_provider,omitempty"`
	DNSToken    string `json:"dns_token,omitempty"`
	DNSZone     string `json:"dns_zone,omitempty"`
}

func DefaultSettings() Settings {
	cacheDir := "/var/lib/3m-ui/acme"
	if cfg := config.Current(); cfg != nil && cfg.Database.Path != "" {
		cacheDir = filepath.Join(filepath.Dir(cfg.Database.Path), "acme")
	}
	return Settings{
		CacheDir:   cacheDir,
		ListenHTTP: ":80",
		ListenTLS:  ":443",
	}
}

// allowedCertKeyPrefixes constrains where manual cert_file / key_file may
// reside. This blocks an administrator mistake (or a compromised admin
// session) from pointing the panel TLS loader at arbitrary files such as
// /etc/shadow or other secrets — only well-known TLS directories are
// permitted.
var allowedCertKeyPrefixes = []string{
	"/etc/ssl/",
	"/etc/3m-ui/",
	"/var/lib/3m-ui/",
	"/etc/letsencrypt/",
	"/root/.acme.sh/",
	"/etc/nginx/ssl/",
	"/etc/caddy/certs/",
}

func isAllowedCertKeyPath(p string) bool {
	clean := filepath.Clean(p)
	for _, prefix := range allowedCertKeyPrefixes {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}

func LoadSettings(db *gorm.DB) (Settings, error) {
	s := DefaultSettings()
	if db == nil {
		return s, nil
	}
	var row models.PanelSetting
	if err := db.Where("key = ?", settingKey).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s, nil
		}
		return s, err
	}
	if strings.TrimSpace(row.Value) == "" {
		return s, nil
	}
	if err := json.Unmarshal([]byte(row.Value), &s); err != nil {
		return DefaultSettings(), err
	}
	s.Domain = strings.TrimSpace(s.Domain)
	s.Email = strings.TrimSpace(s.Email)
	s.CacheDir = strings.TrimSpace(s.CacheDir)
	s.Challenge = strings.TrimSpace(s.Challenge)
	s.DNSProvider = strings.TrimSpace(s.DNSProvider)
	s.DNSToken = strings.TrimSpace(s.DNSToken)
	s.DNSZone = strings.TrimSpace(s.DNSZone)
	if s.CacheDir == "" {
		s.CacheDir = DefaultSettings().CacheDir
	}
	if s.ListenHTTP == "" {
		s.ListenHTTP = ":80"
	}
	if s.ListenTLS == "" {
		s.ListenTLS = ":443"
	}
	return s, nil
}

func SaveSettings(db *gorm.DB, s Settings) error {
	s.Domain = strings.TrimSpace(s.Domain)
	s.Email = strings.TrimSpace(s.Email)
	s.CacheDir = strings.TrimSpace(s.CacheDir)
	if s.CacheDir == "" {
		s.CacheDir = DefaultSettings().CacheDir
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var row models.PanelSetting
	err = db.Where("key = ?", settingKey).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.Create(&models.PanelSetting{Key: settingKey, Value: string(raw)}).Error
	}
	if err != nil {
		return err
	}
	row.Value = string(raw)
	return db.Save(&row).Error
}

// Manager wraps acmez issuers or manual TLS for the panel listener.
type Manager struct {
	mu         sync.Mutex
	settings   Settings
	domainHTTP *domainHTTPIssuer
	ipIssuer   *ipIssuer
	dnsIssuer  *dnsIssuer
}

func NewManager(s Settings) (*Manager, error) {
	m := &Manager{settings: s}
	if !s.Enabled {
		return m, nil
	}
	if err := m.configure(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) configure() error {
	s := m.settings
	if s.CertFile != "" && s.KeyFile != "" {
		// Manual PEM pair — no acmez. Restrict to allowlisted directories so
		// the loader cannot be pointed at arbitrary sensitive files.
		if !isAllowedCertKeyPath(s.CertFile) || !isAllowedCertKeyPath(s.KeyFile) {
			return fmt.Errorf("panel SSL: cert_file/key_file must be under an allowed directory")
		}
		return nil
	}
	if m.ipIssuer != nil {
		m.ipIssuer.close()
		m.ipIssuer = nil
	}
	if m.dnsIssuer != nil {
		m.dnsIssuer.Close()
		m.dnsIssuer = nil
	}
	if m.domainHTTP != nil {
		m.domainHTTP.Close()
		m.domainHTTP = nil
	}
	if s.Domain == "" {
		return fmt.Errorf("panel SSL: domain or public IP is required for Let's Encrypt")
	}
	if err := os.MkdirAll(s.CacheDir, 0o700); err != nil {
		return fmt.Errorf("panel SSL: create cache dir: %w", err)
	}
	if IsIPHost(s.Domain) {
		if NeedsDNS01(s) {
			return fmt.Errorf("panel SSL: DNS-01 cannot be used with an IP address")
		}
		iss, err := newIPIssuer(s.Domain, s.Email, s.CacheDir)
		if err != nil {
			return err
		}
		m.ipIssuer = iss
		return nil
	}
	if NeedsDNS01(s) {
		iss, err := newDNSIssuer(s)
		if err != nil {
			return err
		}
		m.dnsIssuer = iss
		return nil
	}
	if IsWildcardDomain(s.Domain) {
		return fmt.Errorf("panel SSL: wildcard domains require DNS-01 (set challenge=dns-01 and a DNS API token)")
	}
	iss, err := newDomainHTTPIssuer(s.Domain, s.Email, s.CacheDir)
	if err != nil {
		return err
	}
	m.domainHTTP = iss
	return nil
}

// logChainStatus reports a chain-completion result once per load. Operators
// need to know when only a leaf was found: that is the case clients may still
// reject, and no silent downgrade should hide it.
func logChainStatus(scope, certFile string, chain certutil.ChainStatus) {
	if !chain.Checked {
		return
	}
	switch {
	case chain.Incomplete:
		log.Printf("%s: %s contains only a leaf certificate and no matching fullchain/CA/AIA issuer was found; clients that do not fetch AIA intermediates may fail TLS verification", scope, certFile)
	case chain.Source != "":
		log.Printf("%s: completed certificate chain from %s (%d certificates)", scope, chain.Source, chain.Certificates)
	}
}

// TLSConfig returns a *tls.Config suitable for https.Server, or nil if SSL is disabled.
func (m *Manager) TLSConfig() (*tls.Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.settings
	if !s.Enabled {
		return nil, nil
	}
	if s.CertFile != "" && s.KeyFile != "" {
		if !isAllowedCertKeyPath(s.CertFile) || !isAllowedCertKeyPath(s.KeyFile) {
			return nil, fmt.Errorf("panel SSL: cert_file/key_file must be under an allowed directory")
		}
		// Complete the chain before serving: browsers fetch missing AIA
		// intermediates themselves, but Node.js / Go / Dart subscription
		// clients do not, and fail with "unable to verify the first certificate".
		cert, chain, err := certutil.LoadCertificateWithChain(s.CertFile, s.KeyFile)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				// The packaged service runs with ProtectHome=true, so paths
				// under /root are whitelisted but still unreadable at runtime.
				// Say where to put the files instead of only "permission denied".
				return nil, fmt.Errorf("panel SSL: load cert: %w (the 3m-ui service cannot read /root; copy the files to /etc/3m-ui/certs or /var/lib/3m-ui and use those paths)", err)
			}
			return nil, fmt.Errorf("panel SSL: load cert: %w", err)
		}
		logChainStatus("panel SSL", s.CertFile, chain)
		return &tls.Config{Certificates: []tls.Certificate{*cert}, MinVersion: tls.VersionTLS12}, nil
	}
	if m.ipIssuer != nil {
		cert := m.ipIssuer.certificate()
		if cert == nil {
			return nil, fmt.Errorf("panel SSL: IP certificate not ready for %s", s.Domain)
		}
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				if hello != nil {
					for _, p := range hello.SupportedProtos {
						if p == "acme-tls/1" {
							if c := m.ipIssuer.alpnChallengeCert(); c != nil {
								return c, nil
							}
						}
					}
				}
				c := m.ipIssuer.certificate()
				if c == nil {
					return nil, fmt.Errorf("panel SSL: IP certificate missing")
				}
				return c, nil
			},
		}, nil
	}
	if m.dnsIssuer != nil {
		return &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: m.dnsIssuer.GetCertificate,
		}, nil
	}
	if m.domainHTTP != nil {
		return &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: m.domainHTTP.GetCertificate,
		}, nil
	}
	if err := m.configure(); err != nil {
		return nil, err
	}
	// Retry after configure (same branches).
	if m.ipIssuer != nil {
		cert := m.ipIssuer.certificate()
		if cert == nil {
			return nil, fmt.Errorf("panel SSL: IP certificate not ready")
		}
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				if hello != nil {
					for _, p := range hello.SupportedProtos {
						if p == "acme-tls/1" {
							if c := m.ipIssuer.alpnChallengeCert(); c != nil {
								return c, nil
							}
						}
					}
				}
				c := m.ipIssuer.certificate()
				if c == nil {
					return nil, fmt.Errorf("panel SSL: IP certificate missing")
				}
				return c, nil
			},
		}, nil
	}
	if m.dnsIssuer != nil {
		return &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: m.dnsIssuer.GetCertificate,
		}, nil
	}
	if m.domainHTTP != nil {
		return &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: m.domainHTTP.GetCertificate,
		}, nil
	}
	return nil, fmt.Errorf("panel SSL: no certificate issuer configured")
}

func (m *Manager) HTTPHandler(fallback http.Handler) http.Handler {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ipIssuer != nil {
		return m.ipIssuer.httpHandler(fallback)
	}
	if m.domainHTTP != nil {
		return m.domainHTTP.httpHandler(fallback)
	}
	return fallback
}

// MarkChallengeBound tells the IP issuer permanent :80/:443 answer ACME challenges.
func (m *Manager) MarkChallengeBound() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ipIssuer != nil {
		m.ipIssuer.MarkChallengeBound()
	}
}

// EnsureCertificate performs any certificate issuance that was deferred by
// NewManager. For HTTP-01 domains the challenge listener must already be
// bound and serving, otherwise the CA cannot fetch the token (issue #106).
func (m *Manager) EnsureCertificate() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.settings.Enabled {
		return nil
	}
	if m.domainHTTP != nil {
		return m.domainHTTP.ensureCertificate()
	}
	// DNS-01 and manual certs do not need a local challenge listener; they
	// are already resolved synchronously by their constructors.
	return nil
}

// NeedsHTTP01Listener reports whether a bound HTTP-01 listener is required
// before issuance (first-time domain HTTP-01 with no cached certificate).
func (m *Manager) NeedsHTTP01Listener() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.domainHTTP != nil && !m.domainHTTP.hasCertificate()
}

func (m *Manager) Settings() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings
}

// Close stops all background renewal loops owned by the manager. Called when
// panel startup falls back to plain HTTP so issuers do not keep running.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.domainHTTP != nil {
		m.domainHTTP.Close()
		m.domainHTTP = nil
	}
	if m.ipIssuer != nil {
		m.ipIssuer.close()
		m.ipIssuer = nil
	}
	if m.dnsIssuer != nil {
		m.dnsIssuer.Close()
		m.dnsIssuer = nil
	}
}

func (m *Manager) Update(s Settings) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings = s
	if m.domainHTTP != nil {
		m.domainHTTP.Close()
		m.domainHTTP = nil
	}
	if m.ipIssuer != nil {
		m.ipIssuer.close()
		m.ipIssuer = nil
	}
	if m.dnsIssuer != nil {
		m.dnsIssuer.Close()
		m.dnsIssuer = nil
	}
	if !s.Enabled {
		return nil
	}
	return m.configure()
}

// Status reports current SSL configuration for the panel UI.
func Status(db *gorm.DB) map[string]interface{} {
	s, _ := LoadSettings(db)
	hasCache := false
	if s.CacheDir != "" {
		entries, err := os.ReadDir(s.CacheDir)
		hasCache = err == nil && len(entries) > 0
	}
	manual := s.CertFile != "" && s.KeyFile != ""
	// Runtime state is separate from the saved configuration: enabled=true
	// does not mean HTTPS actually started (issue #106).
	rt := GetRuntime()
	publicURL, webPath := PublicURLAndWebPath()
	var panelPort int
	if cfg := config.Current(); cfg != nil {
		panelPort = cfg.Server.Port
	}
	// Prefer the runtime result (the chain this process actually served) over a
	// static re-read of the file: a leaf-only file can be completed in memory.
	certPath := domainCertPath(s)
	chainStatus := certutil.InspectChainFile(certPath)
	if runtimeChain, ok := certutil.ChainStatusForPath(certPath); ok {
		chainStatus = runtimeChain
	}
	// Display copy lives in the frontend i18n catalogue (issue #106). The API
	// reports machine-readable runtime state only, so every UI language renders
	// the same information through t() instead of receiving English strings.
	return map[string]interface{}{
		"enabled":       s.Enabled,
		"domain":        s.Domain,
		"email":         s.Email,
		"cache_dir":     s.CacheDir,
		"cert_file":     s.CertFile,
		"key_file":      s.KeyFile,
		"listen_http":   s.ListenHTTP,
		"listen_tls":    s.ListenTLS,
		"challenge":     s.Challenge,
		"dns_provider":  s.DNSProvider,
		"dns_zone":      s.DNSZone,
		"has_dns_token": strings.TrimSpace(s.DNSToken) != "",
		"mode":          modeLabel(s, manual),
		"is_ip":         IsIPHost(s.Domain),
		"is_wildcard":   IsWildcardDomain(s.Domain),
		"has_cache":     hasCache,
		"cert_path":     certPath,
		// Machine-readable chain state. The frontend renders it through t();
		// no English copy lives in the API (issue #106 convention).
		"chain_status":         chainStatus,
		"chain_source":         chainStatus.Source,
		"ip_profile":           ipCertProfile,
		"engine":               "acmez",
		"runtime_state":        rt.State,
		"runtime_protocol":     rt.Protocol,
		"runtime_listen_addr":  rt.ListenAddr,
		"runtime_entry_url":    rt.EntryURL,
		"runtime_detail":       rt.Detail,
		"runtime_fallback_err": rt.FallbackErr,
		"panel_port":           panelPort,
		"public_url":           publicURL,
		"web_path":             webPath,
		"https_entry_url":      EffectiveEntryURL(s, publicURL, webPath, s.ListenTLS, panelPort, true),
		"http_entry_url":       EffectiveEntryURL(s, publicURL, webPath, fmt.Sprintf(":%d", panelPort), panelPort, false),
	}
}

func modeLabel(s Settings, manual bool) string {
	if !s.Enabled {
		return "disabled"
	}
	if manual {
		return "manual"
	}
	if IsIPHost(s.Domain) {
		return "letsencrypt-ip"
	}
	if NeedsDNS01(s) {
		return "letsencrypt-dns01"
	}
	return "letsencrypt"
}

// LogHint prints a one-line hint after enabling SSL.
func LogHint(s Settings) {
	if !s.Enabled {
		return
	}
	if s.CertFile != "" {
		log.Printf("panel SSL: manual cert %s (listen %s)", s.CertFile, s.ListenTLS)
		return
	}
	if IsIPHost(s.Domain) {
		log.Printf("panel SSL: Let's Encrypt IP (shortlived) for %s (HTTP-01 %s / TLS-ALPN-01 %s, cache %s)",
			s.Domain, s.ListenHTTP, s.ListenTLS, s.CacheDir)
		return
	}
	if NeedsDNS01(s) {
		log.Printf("panel SSL: Let's Encrypt DNS-01 for %s (provider=%s, cache %s)",
			s.Domain, s.DNSProvider, s.CacheDir)
		return
	}
	log.Printf("panel SSL: Let's Encrypt for %s (HTTP %s → TLS %s, cache %s)",
		s.Domain, s.ListenHTTP, s.ListenTLS, s.CacheDir)
}

// certificatePaths is the single source of truth for panel TLS file names.
// Issuers, the status API and the listener bulk-certificate feature all
// resolve paths through here, so the names cannot drift apart again.
//
// mode is "manual", "ip", "dns" or "http". An empty pair means no certificate
// has been configured yet (neither a manual PEM pair nor an ACME domain).
func certificatePaths(cacheDir, domain, certFile, keyFile, mode string) (string, string) {
	if certFile != "" || keyFile != "" {
		return certFile, keyFile
	}
	if cacheDir == "" || domain == "" {
		return "", ""
	}
	switch mode {
	case "ip":
		safe := sanitizeIPFilename(normalizeIPHost(domain))
		return filepath.Join(cacheDir, "ip-"+safe+"-cert.pem"),
			filepath.Join(cacheDir, "ip-"+safe+"-key.pem")
	case "dns":
		safe := strings.ReplaceAll(domain, "*", "_wildcard_")
		return filepath.Join(cacheDir, "dns-"+safe+".crt"),
			filepath.Join(cacheDir, "dns-"+safe+".key")
	case "http":
		d := strings.ToLower(domain)
		return filepath.Join(cacheDir, "http-"+d+".crt"),
			filepath.Join(cacheDir, "http-"+d+".key")
	default:
		return "", ""
	}
}

// sslMode mirrors Manager.configure()'s issuer selection.
func sslMode(s Settings) string {
	if strings.TrimSpace(s.CertFile) != "" || strings.TrimSpace(s.KeyFile) != "" {
		return "manual"
	}
	d := strings.TrimSpace(s.Domain)
	if d == "" {
		return ""
	}
	if IsIPHost(d) {
		return "ip"
	}
	if NeedsDNS01(s) {
		return "dns"
	}
	return "http"
}

// CertificatePaths returns the on-disk PEM paths of the panel certificate and
// private key for the current SSL mode: manual PEM files, or the acmez cache
// files for IP / DNS-01 / HTTP-01 issuance. Both strings are empty when panel
// SSL has no certificate configured yet.
//
// Exported so other packages (notably the listener bulk-certificate feature)
// reuse the same rules instead of guessing file names.
func CertificatePaths(s Settings) (certPath, keyPath string) {
	return certificatePaths(
		strings.TrimSpace(s.CacheDir),
		strings.TrimSpace(s.Domain),
		strings.TrimSpace(s.CertFile),
		strings.TrimSpace(s.KeyFile),
		sslMode(s),
	)
}

func domainCertPath(s Settings) string {
	c, _ := CertificatePaths(s)
	if c == "" {
		return s.CacheDir
	}
	return c
}
