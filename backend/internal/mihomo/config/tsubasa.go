package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tsubasa inbound docs (MetaCubeX/mihomo Alpha, commit 6d6c306d):
//   https://kazeyukiro.github.io/MetaDocs-preview/config/inbound/listeners/tsubasa/
//   https://kazeyukiro.github.io/MetaDocs-preview/config/proxies/tsubasa/
//
// Only the checks stated by the upstream transport/tsubasa.Config.Validate and
// listener/inbound/tsubasa.go TsubasaOption are enforced here, so the panel
// refuses values that the Alpha core would reject on startup.

const (
	tsubasaMinMTU     = 508
	tsubasaMaxMTU     = 65507
	tsubasaMaxCreds   = 64
	tsubasaMaxFECGen  = 1024
	tsubasaMaxReorder = 1 << 16
)

var tsubasaPolicies = map[string]struct{}{
	"": {}, "auto": {}, "padup": {}, "split": {},
}

var tsubasaObfsPrefixes = map[string]struct{}{
	"": {}, "none": {}, "tls": {},
}

// ValidateTsubasaListenerConfig checks the protocol-specific rules for a
// Tsubasa v2 Streams listener.
func ValidateTsubasaListenerConfig(cfg map[string]interface{}) error {
	if cfg == nil {
		return nil
	}

	if err := validateTsubasaCredentials(cfg); err != nil {
		return err
	}
	if err := validateTsubasaNumbers(cfg); err != nil {
		return err
	}
	if err := validateTsubasaDurations(cfg); err != nil {
		return err
	}

	if raw, ok := cfg["policy"]; ok && raw != nil {
		policy := strings.ToLower(strings.TrimSpace(fmt.Sprint(raw)))
		if _, allowed := tsubasaPolicies[policy]; !allowed {
			return fmt.Errorf("tsubasa listener policy must be one of auto, padup, split")
		}
	}
	if raw, ok := cfg["obfs-prefix"]; ok && raw != nil {
		prefix := strings.ToLower(strings.TrimSpace(fmt.Sprint(raw)))
		if _, allowed := tsubasaObfsPrefixes[prefix]; !allowed {
			return fmt.Errorf("tsubasa listener obfs-prefix must be none or tls")
		}
	}
	if raw, ok := cfg["look-site"]; ok && raw != nil {
		site := strings.TrimSpace(fmt.Sprint(raw))
		if site != "" && site != "auto" && site != "none" {
			if _, _, err := splitHostPort(site); err != nil {
				return fmt.Errorf("tsubasa listener look-site must be auto, none or host:port")
			}
		}
	}
	return nil
}

func validateTsubasaCredentials(cfg map[string]interface{}) error {
	shared, _ := cfg["password"].(string)
	shared = strings.TrimSpace(shared)

	users, err := tsubasaStringMap(cfg["users"])
	if err != nil {
		return fmt.Errorf("tsubasa listener users: %w", err)
	}
	refuse, err := tsubasaStringMap(cfg["refuse"])
	if err != nil {
		return fmt.Errorf("tsubasa listener refuse: %w", err)
	}
	for name, reason := range refuse {
		if strings.TrimSpace(reason) == "" {
			return fmt.Errorf("tsubasa listener refuse reason for %q must not be empty", name)
		}
	}

	peers, err := tsubasaPeers(cfg["peers"])
	if err != nil {
		return fmt.Errorf("tsubasa listener peers: %w", err)
	}

	count := len(users) + len(peers)
	if count > tsubasaMaxCreds {
		return fmt.Errorf("tsubasa listener users and peers must not exceed %d credentials", tsubasaMaxCreds)
	}
	if shared == "" && count == 0 {
		return fmt.Errorf("tsubasa listener requires a password or at least one user/peer")
	}

	seen := map[string]string{}
	addPassword := func(owner, pw string) error {
		pw = strings.TrimSpace(pw)
		if pw == "" {
			return fmt.Errorf("tsubasa listener credential for %q must not be empty", owner)
		}
		if prev, exists := seen[pw]; exists {
			return fmt.Errorf("tsubasa listener duplicate password for %q and %q", prev, owner)
		}
		seen[pw] = owner
		return nil
	}
	if shared != "" {
		if err := addPassword("password", shared); err != nil {
			return err
		}
	}
	for name, pw := range users {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("tsubasa listener users key must not be empty")
		}
		if err := addPassword("user "+name, pw); err != nil {
			return err
		}
	}
	for i, peer := range peers {
		if strings.TrimSpace(peer.Username) == "" {
			return fmt.Errorf("tsubasa listener peers[%d] requires username", i)
		}
		if err := addPassword(fmt.Sprintf("peer %s", peer.Username), peer.Password); err != nil {
			return err
		}
		if peer.Refuse != "" && strings.TrimSpace(peer.Refuse) == "" {
			return fmt.Errorf("tsubasa listener peers[%d] refuse reason must not be empty", i)
		}
	}
	return nil
}

type tsubasaPeer struct {
	Username string
	Password string
	Refuse   string
}

func tsubasaPeers(raw interface{}) ([]tsubasaPeer, error) {
	if raw == nil {
		return nil, nil
	}
	var items []interface{}
	switch v := raw.(type) {
	case []interface{}:
		items = v
	case []map[string]interface{}:
		for _, m := range v {
			items = append(items, m)
		}
	default:
		return nil, fmt.Errorf("must be an array of {username, password} objects")
	}
	out := make([]tsubasaPeer, 0, len(items))
	for i, item := range items {
		m, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("peers[%d] must be an object", i)
		}
		out = append(out, tsubasaPeer{
			Username: strings.TrimSpace(tsubasaString(m["username"])),
			Password: tsubasaString(m["password"]),
			Refuse:   tsubasaString(m["refuse"]),
		})
	}
	return out, nil
}

func tsubasaStringMap(raw interface{}) (map[string]string, error) {
	if raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("must be an object mapping usernames to passwords")
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("value for %q must be a string", k)
		}
		out[k] = s
	}
	return out, nil
}

func tsubasaString(raw interface{}) string {
	s, _ := raw.(string)
	return s
}

func validateTsubasaNumbers(cfg map[string]interface{}) error {
	if raw, ok := cfg["mtu"]; ok && raw != nil {
		mtu, ok := optionNumber(raw)
		if !ok || mtu < tsubasaMinMTU || mtu > tsubasaMaxMTU {
			return fmt.Errorf("tsubasa listener mtu must be between %d and %d", tsubasaMinMTU, tsubasaMaxMTU)
		}
	}
	if raw, ok := cfg["window"]; ok && raw != nil {
		w := strings.TrimSpace(fmt.Sprint(raw))
		if w != "" && !strings.EqualFold(w, "auto") && !strings.EqualFold(w, "none") && w != "0" {
			left, right, ok := strings.Cut(w, "-")
			lo, errLo := strconv.ParseUint(strings.TrimSpace(left), 10, 16)
			hi, errHi := strconv.ParseUint(strings.TrimSpace(right), 10, 16)
			if !ok || errLo != nil || errHi != nil || hi < lo {
				return fmt.Errorf("tsubasa listener window must be an IPv4 total length range like 340-560")
			}
		}
	}
	if raw, ok := cfg["conn-window"]; ok && raw != nil {
		size, err := parseTsubasaSize(tsubasaString(raw))
		if err != nil || (size != 0 && size < 256<<10) {
			return fmt.Errorf("tsubasa listener conn-window must be at least 256K (K/M/G binary units)")
		}
	}
	for _, key := range []string{"stream-window", "stream-send-buffer"} {
		if raw, ok := cfg[key]; ok && raw != nil {
			if _, err := parseTsubasaSize(tsubasaString(raw)); err != nil {
				return fmt.Errorf("tsubasa listener %s must use K/M/G binary units", key)
			}
		}
	}
	if raw, ok := cfg["max-rate"]; ok && raw != nil {
		rate := strings.TrimSpace(tsubasaString(raw))
		if rate != "" && rate != "0" && !strings.EqualFold(rate, "none") {
			if _, err := parseTsubasaRate(rate); err != nil {
				return fmt.Errorf("tsubasa listener max-rate: %w", err)
			}
		}
	}
	if raw, ok := cfg["reorder-depth"]; ok && raw != nil {
		depth, ok := optionNumber(raw)
		if !ok || depth < 0 || depth > tsubasaMaxReorder {
			return fmt.Errorf("tsubasa listener reorder-depth must be between 0 and %d", tsubasaMaxReorder)
		}
	}
	if raw, ok := cfg["fec-gen"]; ok && raw != nil {
		gen, ok := optionNumber(raw)
		if !ok || gen < 1 || gen > tsubasaMaxFECGen {
			return fmt.Errorf("tsubasa listener fec-gen must be between 1 and %d", tsubasaMaxFECGen)
		}
	}
	gen := int64(16)
	if v, ok := optionNumber(cfg["fec-gen"]); ok && v > 0 {
		gen = v
	}
	minVal, hasMin := optionNumber(cfg["fec-min"])
	maxVal, hasMax := optionNumber(cfg["fec-max"])
	if hasMin && (minVal < 0 || minVal > gen) {
		return fmt.Errorf("tsubasa listener fec-min must be between 0 and fec-gen")
	}
	if hasMax && (maxVal < minVal || maxVal > gen) {
		return fmt.Errorf("tsubasa listener fec-max must be between fec-min and fec-gen")
	}
	if raw, ok := cfg["fec-target"]; ok && raw != nil {
		target, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(raw)), 64)
		if err != nil || target <= 0 || target >= 1 {
			return fmt.Errorf("tsubasa listener fec-target must be between 0 and 1 (exclusive)")
		}
	}
	return nil
}

func validateTsubasaDurations(cfg map[string]interface{}) error {
	for _, key := range []string{"idle", "reorder-hold", "fec-flush", "fec-adapt"} {
		raw, ok := cfg[key]
		if !ok || raw == nil {
			continue
		}
		value := strings.TrimSpace(tsubasaString(raw))
		if value == "" {
			continue
		}
		d, err := time.ParseDuration(value)
		if err != nil || d < 0 {
			return fmt.Errorf("tsubasa listener %s must be a non-negative duration", key)
		}
	}
	return nil
}

func parseTsubasaSize(value string) (uint64, error) {
	v := strings.TrimSpace(value)
	if v == "" || v == "0" {
		return 0, nil
	}
	shift := map[byte]uint{'k': 10, 'K': 10, 'm': 20, 'M': 20, 'g': 30, 'G': 30}[v[len(v)-1]]
	n, err := strconv.ParseUint(v[:len(v)-1], 10, 64)
	if err != nil || shift == 0 || n == 0 || n > (1<<40)>>shift {
		return 0, fmt.Errorf("invalid size %q", value)
	}
	return n << shift, nil
}

func parseTsubasaRate(rate string) (float64, error) {
	unit := map[byte]float64{'k': 1e3, 'K': 1e3, 'm': 1e6, 'M': 1e6, 'g': 1e9, 'G': 1e9}[rate[len(rate)-1]]
	n, err := strconv.ParseFloat(rate[:len(rate)-1], 64)
	n *= unit
	if err != nil || unit == 0 || n < 1 || n > float64(1<<62) {
		return 0, fmt.Errorf("invalid rate %q", rate)
	}
	return n, nil
}

func splitHostPort(value string) (string, uint16, error) {
	idx := strings.LastIndex(value, ":")
	if idx < 0 {
		return "", 0, fmt.Errorf("missing port")
	}
	host, portStr := value[:idx], value[idx+1:]
	if host == "" || strings.ContainsAny(host, "\x00\r\n \t") {
		return "", 0, fmt.Errorf("invalid host")
	}
	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil || port == 0 {
		return "", 0, fmt.Errorf("invalid port")
	}
	return host, uint16(port), nil
}
