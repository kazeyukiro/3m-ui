package node

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	dbconfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/mui"
	"github.com/kazeyukiro/3m-ui/backend/internal/netutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/protocol"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gopkg.in/yaml.v3"
)

func (h *Handler) CheckConnection(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid node id"})
		return
	}
	l, err := h.svc.GetByID(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "listener not found"})
		return
	}
	if h.svc.mihomo == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "connection check unavailable"})
		return
	}
	result := h.svc.mihomo.CheckConnection(c.Request.Context(), *l, func() (string, error) {
		current, err := h.svc.GetByID(uint(id))
		if err != nil {
			return "", err
		}
		return h.svc.connectionClientYAML(*current)
	}, c.Query("reuse") == "true")
	c.JSON(http.StatusOK, result)
}

// errClientCertificateRequired reports a node that requires a client
// certificate (mTLS) while no diagnostic certificate is configured. The
// checker cannot present credentials it does not have, so it must not run the
// isolated client and misreport the node as unavailable.
var errClientCertificateRequired = errors.New("client certificate required")

// listenerRequiresClientCert reports whether the listener's TLS client-auth
// mode rejects connections without a client certificate. require-any and
// require-and-verify both demand a certificate; verify-if-given does not.
func listenerRequiresClientCert(rawConfig string) bool {
	var cfg map[string]any
	if err := json.Unmarshal([]byte(rawConfig), &cfg); err != nil {
		return false
	}
	authType, _ := cfg["client-auth-type"].(string)
	switch strings.ToLower(strings.TrimSpace(authType)) {
	case "require-any", "require-and-verify":
		return true
	}
	return false
}

// injectDiagnosticClientCert adds the panel-only diagnostic client
// certificate/key to the exported client proxy. Mihomo's outbound TLS block
// enables mTLS with the `certificate` / `private-key` pair (wiki proxies/tls).
// Only the connection-check client sees this copy; subscription and share
// exports are produced elsewhere without these fields.
func injectDiagnosticClientCert(clientYAML, cert, key string) (string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(clientYAML), &doc); err != nil {
		return "", fmt.Errorf("parse client yaml: %w", err)
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) == 0 {
		return "", fmt.Errorf("client yaml has no proxies")
	}
	proxy, ok := proxies[0].(map[string]any)
	if !ok {
		return "", fmt.Errorf("client yaml proxy is not an object")
	}
	proxy["certificate"] = cert
	proxy["private-key"] = key
	patched, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("encode client yaml: %w", err)
	}
	return string(patched), nil
}

// Use the same exporter order and access-profile fallbacks as share export.
// The checker never creates credentials, changes bindings, or trusts a request
// Host as a probe target. The runner preserves the exported endpoint.
func (s *Service) connectionClientYAML(l models.Listener) (string, error) {
	cert := strings.TrimSpace(l.DiagClientCert)
	key := strings.TrimSpace(l.DiagClientKey)
	hasDiagCredential := cert != "" && key != ""
	if !hasDiagCredential && listenerRequiresClientCert(l.Config) {
		return "", errClientCertificateRequired
	}
	clientYAML, err := s.exportedClientYAML(l)
	if err != nil {
		return "", err
	}
	protocolName := strings.ToLower(strings.TrimSpace(l.Protocol))
	if protocolName == "" {
		protocolName = strings.ToLower(strings.TrimSpace(l.Type))
	}
	if hasDiagCredential && dbconfig.ListenerSupportsClientAuth(protocolName) {
		return injectDiagnosticClientCert(clientYAML, cert, key)
	}
	return clientYAML, nil
}

func (s *Service) exportedClientYAML(l models.Listener) (string, error) {
	byListener, err := user.NewService(s.db).ExistingCredentialsByListener()
	if err != nil {
		return "", err
	}
	credentials := byListener[l.ID]
	if _, bound := byListener[l.ID]; bound && len(credentials) == 0 {
		return "", fmt.Errorf("no active credentials")
	}
	ap := protocol.LoadAccessProfile(s.db)
	if strings.TrimSpace(l.PublicPort) == "" {
		l.PublicPort = ap.PublicPort
	}
	if strings.TrimSpace(l.AccessSNI) == "" {
		l.AccessSNI = ap.SNI
	}
	if strings.TrimSpace(l.ClientFingerprint) == "" {
		l.ClientFingerprint = ap.ClientFingerprint
	}
	if strings.TrimSpace(l.AccessALPN) == "" {
		l.AccessALPN = strings.Join(ap.ALPN, ",")
	}
	host := netutil.NormalizeHost(l.PublicHost)
	if host == "" {
		host = netutil.NormalizeHost(ap.PublicHost)
	}
	if host == "" && config.GlobalConfig != nil {
		host = netutil.NormalizeHost(config.GlobalConfig.Server.PublicURL)
	}
	if host == "" {
		return "", fmt.Errorf("client access host is not configured")
	}
	muiCreds := make([]mui.Cred, 0, len(credentials))
	creds := make([]protocol.UserCred, 0, len(credentials))
	for _, c := range credentials {
		muiCreds = append(muiCreds, mui.Cred{Username: c.Username, Password: c.Password, UUID: c.UUID})
		creds = append(creds, protocol.UserCred{Username: c.Username, Password: c.Password, UUID: c.UUID})
	}
	// Prefer panel then registry ClientYAML; fall through when a tier returns
	// shares without YAML so converter can still produce a probe profile.
	if shares, err := mui.BuildShares(l, host, muiCreds); err == nil {
		for _, s := range shares {
			if len(s.ClientYAML) > 0 {
				return string(s.ClientYAML), nil
			}
		}
	}
	if shares, err := protocol.ExportShares(l, host, creds); err == nil {
		for _, s := range shares {
			if s.ClientYAML != "" {
				return s.ClientYAML, nil
			}
		}
	}
	return converter.ExportClientYAML(l, host, credentials)
}
