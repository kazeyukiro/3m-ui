package config

import (
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// OpenVPN outbound option validation.
//
// Mirrors transport/openvpn/config.go ValidateInstallScriptSubset from the
// bundled core (mihomo v1.19.34) so the panel rejects a bad outbound at save
// time with an actionable message instead of writing a config that makes the
// whole core fail to start. Rules that only the core can check at runtime
// (static-key length, certificate/key pairing) are still validated here where
// they are decidable.

var openVPNCiphers = map[string]bool{
	"AES-128-GCM": true, "AES-192-GCM": true, "AES-256-GCM": true,
	"AES-128-CBC": true, "AES-192-CBC": true, "AES-256-CBC": true,
	"CHACHA20-POLY1305": true,
}

var openVPNAuth = map[string]bool{
	"MD5": true, "SHA1": true, "SHA256": true, "SHA384": true, "SHA512": true,
}

var openVPNNonNegative = []string{"ping", "ping-restart", "tran-window", "handshake-timeout", "mtu"}

func openVPNString(opts map[string]interface{}, key string) string {
	value, _ := opts[key].(string)
	return strings.TrimSpace(value)
}

// openVPNInt accepts the JSON (float64), YAML (int) and weakly typed (string)
// shapes the same option can arrive in through the API and stored config.
func openVPNInt(opts map[string]interface{}, key string) (int64, bool, error) {
	value, present := opts[key]
	if !present || value == nil {
		return 0, false, nil
	}
	switch v := value.(type) {
	case int:
		return int64(v), true, nil
	case int64:
		return v, true, nil
	case float64:
		if v != math.Trunc(v) {
			return 0, false, fmt.Errorf("%s must be an integer", key)
		}
		return int64(v), true, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false, nil
		}
		parsed, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return 0, false, fmt.Errorf("%s must be an integer", key)
		}
		return parsed, true, nil
	default:
		return 0, false, fmt.Errorf("%s must be an integer", key)
	}
}

func openVPNIsPEM(value string) bool {
	block, _ := pem.Decode([]byte(value))
	return block != nil
}

// decodeOpenVPNStaticKey mirrors the core's DecodeStaticKey: strip the header /
// footer lines and comments, hex-decode the rest, and require exactly 256 bytes
// (2048 bits). Accepting an arbitrary string here would make the whole core
// fail to load after the outbound was saved.
func decodeOpenVPNStaticKey(value string) ([]byte, error) {
	hexLines := make([]string, 0, 16)
	for _, raw := range strings.Split(value, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, "-----BEGIN OpenVPN Static key") ||
			strings.HasPrefix(line, "-----END OpenVPN Static key") {
			continue
		}
		hexLines = append(hexLines, line)
	}
	key, err := hex.DecodeString(strings.Join(hexLines, ""))
	if err != nil {
		return nil, fmt.Errorf("is not valid hexadecimal")
	}
	if len(key) != 256 {
		return nil, fmt.Errorf("must be a 256-byte static key, got %d bytes", len(key))
	}
	return key, nil
}

func validateOpenVPNOptions(p ProxyEntry) error {
	opts := p.Options

	if proto := strings.ToLower(openVPNString(opts, "proto")); proto != "" {
		switch proto {
		case "udp", "udp4", "tcp", "tcp-client", "tcp4", "tcp4-client":
		default:
			return fmt.Errorf("openvpn proto must be udp or tcp, got %q", proto)
		}
	}
	if dev := strings.ToLower(openVPNString(opts, "dev")); dev != "" && dev != "tun" {
		return fmt.Errorf("openvpn dev only supports tun, got %q", dev)
	}
	if cipher := strings.ToUpper(openVPNString(opts, "cipher")); cipher != "" && cipher != "AES-CBC" && !openVPNCiphers[cipher] {
		return fmt.Errorf("unsupported openvpn cipher %q", cipher)
	}
	if auth := strings.ToUpper(openVPNString(opts, "auth")); auth != "" && auth != "SHA-1" && !openVPNAuth[auth] {
		return fmt.Errorf("unsupported openvpn auth %q", auth)
	}
	if compLZO := strings.ToLower(openVPNString(opts, "comp-lzo")); compLZO != "" {
		switch compLZO {
		case "yes", "no", "adaptive":
		default:
			return fmt.Errorf("openvpn comp-lzo must be yes, no or adaptive, got %q", compLZO)
		}
	}
	if direction := openVPNString(opts, "key-direction"); direction != "" && direction != "0" && direction != "1" {
		return fmt.Errorf("openvpn key-direction must be 0 or 1, got %q", direction)
	}

	// Data channel: the negotiated list and its fallback use the same closed set.
	if raw, present := opts["data-ciphers"]; present && raw != nil {
		list, ok := raw.([]interface{})
		if !ok {
			if strs, ok := raw.([]string); ok {
				list = make([]interface{}, len(strs))
				for i, s := range strs {
					list[i] = s
				}
			} else {
				return fmt.Errorf("openvpn data-ciphers must be a list")
			}
		}
		for _, item := range list {
			name, _ := item.(string)
			name = strings.ToUpper(strings.TrimSpace(name))
			if name != "" && !openVPNCiphers[name] {
				return fmt.Errorf("unsupported openvpn data-ciphers entry %q", name)
			}
		}
	}
	if fallback := strings.ToUpper(openVPNString(opts, "data-ciphers-fallback")); fallback != "" && !openVPNCiphers[fallback] {
		return fmt.Errorf("unsupported openvpn data-ciphers-fallback %q", fallback)
	}

	// tls-auth / tls-crypt / tls-crypt-v2 are mutually exclusive.
	tlsAuth := openVPNString(opts, "tls-auth") != ""
	tlsCrypt := openVPNString(opts, "tls-crypt") != ""
	tlsCryptV2 := openVPNString(opts, "tls-crypt-v2") != ""
	if tlsAuth && (tlsCrypt || tlsCryptV2) {
		return fmt.Errorf("openvpn tls-auth cannot be combined with tls-crypt or tls-crypt-v2")
	}
	if tlsCrypt && tlsCryptV2 {
		return fmt.Errorf("openvpn tls-crypt cannot be combined with tls-crypt-v2")
	}
	if tlsAuth {
		if _, err := decodeOpenVPNStaticKey(openVPNString(opts, "tls-auth")); err != nil {
			return fmt.Errorf("openvpn tls-auth %w", err)
		}
	}
	if tlsCrypt {
		if _, err := decodeOpenVPNStaticKey(openVPNString(opts, "tls-crypt")); err != nil {
			return fmt.Errorf("openvpn tls-crypt %w", err)
		}
	}

	// Authentication: either a client certificate pair or auth-user-pass.
	cert := openVPNString(opts, "cert")
	key := openVPNString(opts, "key")
	if (cert == "") != (key == "") {
		return fmt.Errorf("openvpn cert and key must both be set when using client certificate auth")
	}
	if cert != "" {
		if !openVPNIsPEM(cert) {
			return fmt.Errorf("openvpn cert is not a PEM block")
		}
		if !openVPNIsPEM(key) {
			return fmt.Errorf("openvpn key is not a PEM block")
		}
	}
	if cert == "" && openVPNString(opts, "username") == "" {
		return fmt.Errorf("openvpn requires either cert+key or username")
	}
	if ca := openVPNString(opts, "ca"); !openVPNIsPEM(ca) {
		return fmt.Errorf("openvpn ca must be an inline PEM certificate block")
	}

	for _, name := range openVPNNonNegative {
		value, present, err := openVPNInt(opts, name)
		if err != nil {
			return err
		}
		if present && value < 0 {
			return fmt.Errorf("openvpn %s must be non-negative", name)
		}
	}

	if raw, present := opts["ip-stack"]; present && raw != nil {
		stack, ok := raw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("openvpn ip-stack must be an object")
		}
		if mode, _ := stack["mode"].(string); mode != "" {
			switch mode {
			case "auto", "gvisor", "mips":
			default:
				return fmt.Errorf("openvpn ip-stack mode must be auto, gvisor or mips, got %q", mode)
			}
		}
		if cc, _ := stack["congestion-controller"].(string); cc != "" {
			switch cc {
			case "cubic", "reno", "bbr", "bbr3":
			default:
				return fmt.Errorf("unsupported openvpn congestion-controller %q", cc)
			}
		}
	}

	return nil
}
