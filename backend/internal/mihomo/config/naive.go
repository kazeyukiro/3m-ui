package config

import (
	"fmt"
	"strings"
)

// Naive listener docs (MetaDocs-preview):
//   https://kazeyukiro.github.io/MetaDocs-preview/config/inbound/listeners/naive/
//
// Top-level listener fields documented there:
//   users: [{username, password}]
//   network: ["tcp", "udp"]            (default tcp only)
//   certificate / private-key           (PEM content or file path)
//   client-auth-type                    "", request, require-any, verify-if-given, require-and-verify
//   client-auth-cert
//   ech-key
//   congestion-controller               cubic, new_reno, bbr_meta_v1, bbr_meta_v2, bbr (QUIC only)
//   cwnd                                (packets; 0 uses default 32)
//   bbr-profile                         standard, conservative, aggressive

var naiveNetworkAllowed = map[string]struct{}{"tcp": {}, "udp": {}}

var naiveClientAuthTypes = map[string]struct{}{
	"":                   {},
	"request":            {},
	"require-any":        {},
	"verify-if-given":    {},
	"require-and-verify": {},
}

var naiveCongestionControllers = map[string]struct{}{
	"cubic":       {},
	"new_reno":    {},
	"bbr_meta_v1": {},
	"bbr_meta_v2": {},
	"bbr":         {},
}

var naiveBBRProfiles = map[string]struct{}{
	"standard":     {},
	"conservative": {},
	"aggressive":   {},
}

// NaiveListenerNetworks returns the normalized `network` values from listener
// config. Missing or empty means the documented default: tcp only.
func NaiveListenerNetworks(cfg map[string]interface{}) []string {
	if cfg == nil {
		return nil
	}
	return NormalizeNaiveNetwork(cfg["network"])
}

// NormalizeNaiveNetwork accepts the documented list form (and a bare string
// for legacy/hand-edited JSON) and returns lower-cased trimmed values.
func NormalizeNaiveNetwork(raw interface{}) []string {
	var out []string
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			out = append(out, s)
		}
	}
	switch v := raw.(type) {
	case []string:
		for _, item := range v {
			add(item)
		}
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				add(s)
			} else if item != nil {
				add(fmt.Sprint(item))
			}
		}
	case string:
		add(v)
	}
	return out
}

// NaiveListenerHasUDP reports whether the config enables the udp (QUIC)
// transport. When false the listener is tcp-only, where the docs allow
// omitting certificate/private-key for plaintext HTTP/1.1 on trusted networks.
func NaiveListenerHasUDP(cfg map[string]interface{}) bool {
	for _, n := range NaiveListenerNetworks(cfg) {
		if n == "udp" {
			return true
		}
	}
	return false
}

// ValidateNaiveListenerConfig enforces only the rules stated in the Naive
// listener docs.
func ValidateNaiveListenerConfig(cfg map[string]interface{}) error {
	if cfg == nil {
		return nil
	}

	// users: at least one {username, password}.
	rawUsers, ok := cfg["users"]
	if !ok || rawUsers == nil {
		return fmt.Errorf("naive listener requires at least one user (users: [{username, password}])")
	}
	users, ok := rawUsers.([]interface{})
	if !ok {
		if typed, okTyped := rawUsers.([]map[string]interface{}); okTyped {
			users = make([]interface{}, 0, len(typed))
			for _, row := range typed {
				users = append(users, row)
			}
		} else {
			return fmt.Errorf("naive listener users must be an array of {username, password} objects")
		}
	}
	if len(users) == 0 {
		return fmt.Errorf("naive listener requires at least one user")
	}
	for i, raw := range users {
		row, ok := raw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("naive listener users[%d] must be an object", i)
		}
		username, _ := row["username"].(string)
		password, _ := row["password"].(string)
		if strings.TrimSpace(username) == "" {
			return fmt.Errorf("naive listener users[%d] requires username", i)
		}
		if strings.TrimSpace(password) == "" {
			return fmt.Errorf("naive listener users[%d] requires password", i)
		}
	}

	// network: optional; documented values are tcp and udp.
	if rawNet, present := cfg["network"]; present && rawNet != nil {
		nets := NormalizeNaiveNetwork(rawNet)
		if len(nets) == 0 {
			return fmt.Errorf("naive listener network must include tcp and/or udp")
		}
		for _, n := range nets {
			if _, ok := naiveNetworkAllowed[n]; !ok {
				return fmt.Errorf("naive listener network must contain only tcp or udp")
			}
		}
	}

	// certificate / private-key come as a pair. udp (QUIC) requires them;
	// tcp-only may omit both for plaintext HTTP/1.1 on trusted networks.
	cert := naiveHasString(cfg["certificate"])
	key := naiveHasString(cfg["private-key"])
	if cert != key {
		return fmt.Errorf("naive listener requires certificate and private-key together")
	}
	if NaiveListenerHasUDP(cfg) && !(cert && key) {
		return fmt.Errorf("naive listener requires certificate and private-key when network includes udp (QUIC)")
	}

	// client-auth-type / client-auth-cert
	authType, _ := cfg["client-auth-type"].(string)
	authType = strings.ToLower(strings.TrimSpace(authType))
	if _, ok := naiveClientAuthTypes[authType]; !ok {
		return fmt.Errorf("naive listener client-auth-type must be one of request, require-any, verify-if-given, require-and-verify")
	}
	if (authType == "verify-if-given" || authType == "require-and-verify") && !naiveHasString(cfg["client-auth-cert"]) {
		return fmt.Errorf("naive listener client-auth-cert is required when client-auth-type is %s", authType)
	}

	if raw, ok := cfg["congestion-controller"]; ok && raw != nil {
		cc, _ := raw.(string)
		cc = strings.ToLower(strings.TrimSpace(cc))
		if cc != "" {
			if _, ok := naiveCongestionControllers[cc]; !ok {
				return fmt.Errorf("naive listener congestion-controller must be one of cubic, new_reno, bbr_meta_v1, bbr_meta_v2, bbr")
			}
		}
	}

	if raw, ok := cfg["cwnd"]; ok && raw != nil {
		cwnd, okNum := optionNumber(raw)
		if !okNum {
			return fmt.Errorf("naive listener cwnd must be an integer")
		}
		if cwnd < 0 {
			return fmt.Errorf("naive listener cwnd must be non-negative")
		}
	}

	if raw, ok := cfg["bbr-profile"]; ok && raw != nil {
		profile, _ := raw.(string)
		profile = strings.ToLower(strings.TrimSpace(profile))
		if profile != "" {
			if _, ok := naiveBBRProfiles[profile]; !ok {
				return fmt.Errorf("naive listener bbr-profile must be one of standard, conservative, aggressive")
			}
		}
	}

	return nil
}

func naiveHasString(v interface{}) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

// naiveListenerNeedsCert reports whether the panel must mint TLS material for
// a naive listener. QUIC (udp) always needs a certificate; tcp-only may stay
// plaintext when the operator leaves the pair empty.
func naiveListenerNeedsCert(cfg map[string]interface{}) bool {
	return NaiveListenerHasUDP(cfg)
}
