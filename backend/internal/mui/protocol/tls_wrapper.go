package protocol

import (
	"net"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/mui/domain"
)

// shadowTLSOf returns the wrapper config only when the listener actually uses
// ShadowTLS, so callers do not have to repeat the type check.
func shadowTLSOf(security domain.VLESSSecuritySpec) *domain.ShadowTLSConfig {
	if security.Type != domain.VLESSSecurityShadowTLS {
		return nil
	}
	return security.ShadowTLS
}

// ShadowTLS wraps the listener in a second TLS layer that terminates at the
// masquerade host in handshake.dest. Clients must therefore send that host as
// SNI, not the listener's access_sni or certificate name, and a share link has
// to carry the wrapper password/version explicitly — otherwise the node is
// imported as plain TLS and the handshake fails at the wrapper.
func shadowTLSClientHost(config *domain.ShadowTLSConfig) string {
	if config == nil {
		return ""
	}
	return hostWithoutPort(config.Handshake.Destination)
}

func shadowTLSClientPassword(config *domain.ShadowTLSConfig, userName string) string {
	if config == nil {
		return ""
	}
	// ShadowTLS v3 authenticates per user; v1/v2 use the listener password.
	if config.Version == 3 && len(config.Users) > 0 {
		for _, candidate := range config.Users {
			if candidate.Name == userName && candidate.Password != "" {
				return candidate.Password
			}
		}
		if config.Users[0].Password != "" {
			return config.Users[0].Password
		}
	}
	return config.Password
}

func shadowTLSShareParams(config *domain.ShadowTLSConfig, userName string) map[string]string {
	if config == nil {
		return nil
	}
	password := shadowTLSClientPassword(config, userName)
	if password == "" {
		return nil
	}
	version := config.Version
	if version <= 0 {
		version = 3
	}
	params := map[string]string{
		"shadow-tls-password": password,
		"shadow-tls-version":  strconv.Itoa(version),
	}
	if host := shadowTLSClientHost(config); host != "" {
		params["shadow-tls-sni"] = host
	}
	return params
}

// hostWithoutPort normalizes a host:port destination into the bare hostname.
// Bare hosts, unix-style destinations and IPv6 literals are returned unchanged
// apart from bracket stripping.
func hostWithoutPort(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(value, "[]")
}
