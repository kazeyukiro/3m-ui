package protocol

import (
	"github.com/kazeyukiro/3m-ui/backend/internal/mui/domain"
	shared "github.com/kazeyukiro/3m-ui/backend/internal/protocol"
)

// The wrapper rules live in internal/protocol so the panel port, the registry
// and the subscription converter cannot drift apart again. These adapters only
// map the typed panel config onto the shared representation.

func shadowTLSOf(security domain.VLESSSecuritySpec) *domain.ShadowTLSConfig {
	if security.Type != domain.VLESSSecurityShadowTLS {
		return nil
	}
	return security.ShadowTLS
}

func shadowTLSConfigUsers(config *domain.ShadowTLSConfig) []shared.ShadowTLSUser {
	if config == nil {
		return nil
	}
	users := make([]shared.ShadowTLSUser, 0, len(config.Users))
	for _, user := range config.Users {
		users = append(users, shared.ShadowTLSUser{Name: user.Name, Password: user.Password})
	}
	return users
}

// shadowTLSClientHost is the masquerade host the wrapper terminates TLS at.
// The panel certificate / access_sni is a different identity and must not be
// used as the client SNI.
func shadowTLSClientHost(config *domain.ShadowTLSConfig) string {
	if config == nil {
		return ""
	}
	return shared.ShadowTLSHostValue(config.Handshake.Destination)
}

func shadowTLSClientPassword(config *domain.ShadowTLSConfig, userName string) string {
	if config == nil {
		return ""
	}
	return shared.ShadowTLSClientSecret(config.Version, config.Password, shadowTLSConfigUsers(config), userName)
}

func shadowTLSShareParams(config *domain.ShadowTLSConfig, userName string) map[string]string {
	if config == nil {
		return nil
	}
	return shared.ShadowTLSParams(config.Version, config.Password, shadowTLSConfigUsers(config), config.Handshake.Destination, userName)
}

// hostWithoutPort normalizes a host:port destination into the bare hostname.
func hostWithoutPort(value string) string {
	return shared.ShadowTLSHostValue(value)
}
