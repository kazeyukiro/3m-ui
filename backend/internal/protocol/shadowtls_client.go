package protocol

import (
	"net"
	"strconv"
	"strings"
)

// ShadowTLSUser is one entry of the wrapper's v3 user table.
type ShadowTLSUser struct {
	Name     string
	Password string
}

// ShadowTLSVersion normalizes the stored wrapper version. The field is written
// by the panel as a JSON number and read back as float64, so a string-only
// assertion silently drops "5" and falls back to the default. Missing or
// non-positive values mean v3, which is also the mihomo default.
func ShadowTLSVersion(raw interface{}) int {
	switch value := raw.(type) {
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n > 0 {
			return n
		}
	case float64:
		if n := int(value); n > 0 {
			return n
		}
	case float32:
		if n := int(value); n > 0 {
			return n
		}
	case int:
		if value > 0 {
			return value
		}
	case int64:
		if value > 0 {
			return int(value)
		}
	}
	return 3
}

// ShadowTLSHost returns the masquerade host of an enabled ShadowTLS block.
// The wrapper terminates TLS at handshake.dest; the panel certificate and
// access_sni are not identities the client may verify.
func ShadowTLSHost(cfg map[string]interface{}) string {
	block, ok := cfg["shadow-tls"].(map[string]interface{})
	if !ok || !boolFrom(block, "enable") {
		return ""
	}
	handshake, ok := block["handshake"].(map[string]interface{})
	if !ok {
		return ""
	}
	dest, _ := handshake["dest"].(string)
	return ShadowTLSHostValue(dest)
}

// ShadowTLSHostValue strips the port from a handshake destination.
func ShadowTLSHostValue(dest string) string {
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(dest); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(dest, "[]")
}

// ShadowTLSClientSecret resolves the password one subscriber must present.
// v3 authenticates per user (users[].password); v1/v2 use the listener-wide
// password. A v3 block without a matching user falls back to the first entry,
// which is what mihomo itself does for a single-account listener.
func ShadowTLSClientSecret(version int, listenerPassword string, users []ShadowTLSUser, username string) string {
	listenerPassword = strings.TrimSpace(listenerPassword)
	if version >= 3 && len(users) > 0 {
		for _, user := range users {
			if strings.TrimSpace(user.Name) == strings.TrimSpace(username) && strings.TrimSpace(user.Password) != "" {
				return strings.TrimSpace(user.Password)
			}
		}
		for _, user := range users {
			if strings.TrimSpace(user.Password) != "" {
				return strings.TrimSpace(user.Password)
			}
		}
	}
	return listenerPassword
}

// ShadowTLSParams builds the URI parameters for one subscriber. The result is
// nil when the block is disabled or has no client secret, so callers can merge
// it unconditionally.
func ShadowTLSParams(version int, listenerPassword string, users []ShadowTLSUser, dest, username string) map[string]string {
	password := ShadowTLSClientSecret(version, listenerPassword, users, username)
	if password == "" {
		return nil
	}
	if version <= 0 {
		version = 3
	}
	params := map[string]string{
		"shadow-tls-password": password,
		"shadow-tls-version":  strconv.Itoa(version),
	}
	if host := ShadowTLSHostValue(dest); host != "" {
		params["shadow-tls-sni"] = host
	}
	return params
}

// ShadowTLSClientParams is the raw-config adapter used by the URI and client
// YAML builders that start from a decoded listener config.
func ShadowTLSClientParams(cfg map[string]interface{}, username string) map[string]string {
	block, ok := cfg["shadow-tls"].(map[string]interface{})
	if !ok || !boolFrom(block, "enable") {
		return nil
	}
	password, _ := block["password"].(string)
	version := ShadowTLSVersion(block["version"])
	return ShadowTLSParams(version, password, shadowTLSUsersFromConfig(block), shadowTLSHandshakeDest(block), username)
}

// ShadowTLSUserList extracts the v3 user table from a raw config block for
// callers that build the wrapper themselves.
func ShadowTLSUserList(cfg map[string]interface{}) []ShadowTLSUser {
	block, ok := cfg["shadow-tls"].(map[string]interface{})
	if !ok {
		return nil
	}
	return shadowTLSUsersFromConfig(block)
}

func shadowTLSUsersFromConfig(block map[string]interface{}) []ShadowTLSUser {
	raw, ok := block["users"].([]interface{})
	if !ok {
		return nil
	}
	users := make([]ShadowTLSUser, 0, len(raw))
	for _, item := range raw {
		entry, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := entry["name"].(string)
		password, _ := entry["password"].(string)
		users = append(users, ShadowTLSUser{Name: name, Password: password})
	}
	return users
}

func shadowTLSHandshakeDest(block map[string]interface{}) string {
	handshake, ok := block["handshake"].(map[string]interface{})
	if !ok {
		return ""
	}
	dest, _ := handshake["dest"].(string)
	return dest
}
