package config

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/sudokukey"
)

// Sudoku listener fields follow MetaCubeX/mihomo v1.19.36
// listener/inbound/sudoku.go and transport/sudoku/config.go:
// https://wiki.metacubex.one/config/inbound/listeners/sudoku/
//
// Upstream has no `version` field: non-empty `users` selects v2 (tsudoku),
// omitted or empty `users` selects v1.

// ValidateSudokuListenerConfig validates a full Sudoku panel listener config.
// In panel configs, `key` is the v1 shared key or the v2 server X25519 private
// key, and each `users[].key` may be either a 40-byte user credential or a
// 32-byte user private key (SudokuCompiler converts private keys to
// credentials for the core's server YAML, and uses them for client export).
func ValidateSudokuListenerConfig(values map[string]interface{}) error {
	key := strings.TrimSpace(sudokuStr(values, "key"))
	if key == "" {
		return fmt.Errorf("sudoku inbound requires key")
	}
	return ValidateSudokuListenerValues(values)
}

// ValidateSudokuListenerValues checks field values and cross-field rules that
// mihomo enforces at startup (or that the wiki specifies for Sudoku), without
// requiring `key` to be present so partial field maps can be checked.
func ValidateSudokuListenerValues(values map[string]interface{}) error {
	if values == nil {
		return fmt.Errorf("sudoku configuration must be an object")
	}
	key := strings.TrimSpace(sudokuStr(values, "key"))
	rows, err := sudokuUserMaps(values["users"])
	if err != nil {
		return err
	}
	isV2 := len(rows) > 0

	// padding-rate is used by both v1 and v2 (upstream ProtocolConfig.Validate
	// and newV2 both reject values outside [0, 1]).
	if v, ok := values["padding-rate"]; ok && v != nil {
		rate, ok := sudokuNumber(v)
		if !ok || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 || rate > 1 {
			return fmt.Errorf("sudoku padding-rate must be a number between 0 and 1")
		}
	}

	udpMode := strings.TrimSpace(sudokuStr(values, "udp-mode"))
	if udpMode != "" {
		switch udpMode {
		case "on", "off", "force":
		default:
			return fmt.Errorf(`sudoku udp-mode must be on, off or force`)
		}
		if !isV2 {
			return fmt.Errorf("udp-mode is for sudoku v2, which takes users")
		}
	}

	if isV2 {
		if key != "" && !sudokukey.IsPrivateKey(key) {
			return fmt.Errorf("sudoku v2 key must be the server private key (32-byte base64url from mihomo generate sudoku-v2-keypair)")
		}
		for i, row := range rows {
			uKey := strings.TrimSpace(sudokuStr(row, "key"))
			if uKey == "" {
				return fmt.Errorf("sudoku users[%d].key is required (user credential or user private key)", i)
			}
			if !sudokukey.IsCredential(uKey) && !sudokukey.IsPrivateKey(uKey) {
				return fmt.Errorf("sudoku users[%d].key must be a 40-byte user credential or a 32-byte user private key (base64url)", i)
			}
			if alias, ok := row["alias"]; ok && alias != nil {
				if _, ok := alias.(string); !ok {
					return fmt.Errorf("sudoku users[%d].alias must be a string", i)
				}
			}
		}
	} else {
		if aead := strings.TrimSpace(sudokuStr(values, "aead-method")); aead != "" {
			switch aead {
			case "chacha20-poly1305", "aes-128-gcm", "none":
			default:
				return fmt.Errorf("sudoku aead-method must be chacha20-poly1305, aes-128-gcm, or none")
			}
		}
		if ht := values["handshake-timeout"]; ht != nil {
			secs, ok := sudokuNumber(ht)
			if !ok || math.Trunc(secs) != secs || secs < 0 {
				return fmt.Errorf("sudoku handshake-timeout must be a non-negative integer (seconds)")
			}
		}
		if p, ok := values["enable-pure-downlink"]; ok && p != nil {
			if _, ok := p.(bool); !ok {
				return fmt.Errorf("sudoku enable-pure-downlink must be a boolean")
			}
		}
		if d, ok := values["disable-http-mask"]; ok && d != nil {
			if _, ok := d.(bool); !ok {
				return fmt.Errorf("sudoku disable-http-mask must be a boolean")
			}
		}

		// padding-min / padding-max appear in the wiki v1 example with 0-100
		// bounds, though mihomo's SudokuOption struct only reads padding-rate.
		// Keep validating their documented ranges when present; the compiler
		// omits them from the core YAML.
		minV, minOK := sudokuNumber(values["padding-min"])
		maxV, maxOK := sudokuNumber(values["padding-max"])
		if values["padding-min"] != nil && (!minOK || minV < 0 || minV > 100) {
			return fmt.Errorf("sudoku padding-min must be between 0 and 100")
		}
		if values["padding-max"] != nil && (!maxOK || maxV < 0 || maxV > 100) {
			return fmt.Errorf("sudoku padding-max must be between 0 and 100")
		}
		if minOK && maxOK && maxV < minV {
			return fmt.Errorf("sudoku padding-max must be greater than or equal to padding-min")
		}

		upEntropy, downEntropy, ok := sudokuTableEntropy(sudokuStr(values, "table-type"))
		if !ok {
			return fmt.Errorf("sudoku table-type must be prefer_ascii, prefer_entropy, ascii, entropy or up_<ascii|entropy>_down_<ascii|entropy>")
		}
		// Upstream customPatternForToken only passes custom patterns to entropy
		// directions; custom-tables non-empty overrides custom-table.
		if upEntropy || downEntropy {
			rawTables := sudokuCustomRaw(values["custom-tables"])
			if len(rawTables) > 0 {
				for i, item := range rawTables {
					s, ok := item.(string)
					if !ok {
						return fmt.Errorf("sudoku custom-tables[%d] must be a string", i)
					}
					if strings.TrimSpace(s) != "" && !validSudokuCustomPattern(s) {
						return fmt.Errorf("sudoku custom-tables[%d] must have 8 characters: exactly 2 x, 2 p, and 4 v", i)
					}
				}
			} else if s := strings.TrimSpace(sudokuStr(values, "custom-table")); s != "" && !validSudokuCustomPattern(s) {
				return fmt.Errorf("sudoku custom-table must have 8 characters: exactly 2 x, 2 p, and 4 v")
			}
		}
	}

	if m := strings.TrimSpace(sudokuStr(values, "http-mask-mode")); m != "" {
		if !validSudokuHTTPMaskMode(m) {
			return fmt.Errorf("sudoku http-mask-mode must be legacy, stream, poll, auto or ws")
		}
	}
	if pr := strings.TrimSpace(sudokuStr(values, "path-root")); pr != "" && !isV2 && !validSudokuPathRoot(pr) {
		return fmt.Errorf("sudoku path-root must be a single path segment (letters, digits, '-' or '_')")
	}

	if hmRaw, ok := values["httpmask"]; ok && hmRaw != nil {
		hm, ok := hmRaw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("sudoku httpmask must be an object")
		}
		if d, ok := hm["disable"]; ok && d != nil {
			if _, ok := d.(bool); !ok {
				return fmt.Errorf("sudoku httpmask.disable must be a boolean")
			}
		}
		mode := strings.TrimSpace(sudokuStr(hm, "mode"))
		pathRoot := strings.TrimSpace(sudokuStr(hm, "path-root"))
		if isV2 {
			// Upstream NewSudoku rejects non-empty httpmask mode/path-root for v2.
			if mode != "" || pathRoot != "" {
				return fmt.Errorf("sudoku inbound httpmask: mode and path-root are for version 1")
			}
			// Upstream newV2: force serves no TCP, so httpmask (which runs over
			// TCP) must be disabled or omitted. Omitted httpmask means disabled.
			disable, _ := hm["disable"].(bool)
			if udpMode == "force" && !disable {
				return fmt.Errorf(`sudoku: httpmask comes over tcp, which a server with udp-mode force does not serve`)
			}
		} else {
			if mode != "" && !validSudokuHTTPMaskMode(mode) {
				return fmt.Errorf("sudoku httpmask mode must be legacy, stream, poll, auto or ws")
			}
			if pathRoot != "" && !validSudokuPathRoot(pathRoot) {
				return fmt.Errorf("sudoku httpmask path-root must be a single path segment (letters, digits, '-' or '_')")
			}
		}
	}

	if fb := strings.TrimSpace(sudokuStr(values, "fallback")); fb != "" {
		if err := validateSudokuFallback(fb, isV2); err != nil {
			return err
		}
	}
	return nil
}

func sudokuTableEntropy(tableType string) (upEntropy, downEntropy, ok bool) {
	tokenEntropy := func(tok string) (bool, bool) {
		switch strings.ToLower(strings.TrimSpace(tok)) {
		case "ascii", "prefer_ascii":
			return false, true
		case "", "entropy", "prefer_entropy":
			return true, true
		default:
			return false, false
		}
	}
	raw := strings.ToLower(strings.TrimSpace(tableType))
	if e, tokOK := tokenEntropy(raw); tokOK {
		return e, e, true
	}
	if !strings.HasPrefix(raw, "up_") {
		return false, false, false
	}
	parts := strings.SplitN(strings.TrimPrefix(raw, "up_"), "_down_", 2)
	if len(parts) != 2 {
		return false, false, false
	}
	up, upOK := tokenEntropy(parts[0])
	down, downOK := tokenEntropy(parts[1])
	if !upOK || !downOK {
		return false, false, false
	}
	return up, down, true
}

func sudokuCustomRaw(raw interface{}) []interface{} {
	switch v := raw.(type) {
	case []interface{}:
		return v
	case []string:
		out := make([]interface{}, len(v))
		for i, s := range v {
			out[i] = s
		}
		return out
	default:
		return nil
	}
}

func validSudokuHTTPMaskMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "legacy", "stream", "poll", "auto", "ws":
		return true
	default:
		return false
	}
}

func sudokuUserMaps(raw interface{}) ([]map[string]interface{}, error) {
	if raw == nil {
		return nil, nil
	}
	switch list := raw.(type) {
	case []interface{}:
		out := make([]map[string]interface{}, 0, len(list))
		for i, item := range list {
			m, ok := item.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("sudoku users[%d] must be an object with key and optional alias", i)
			}
			out = append(out, m)
		}
		return out, nil
	case []map[string]interface{}:
		return list, nil
	default:
		return nil, fmt.Errorf("sudoku users must be an array of {key, alias} objects")
	}
}

func validSudokuCustomPattern(pattern string) bool {
	cleaned := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(pattern), " ", ""))
	if len(cleaned) != 8 {
		return false
	}
	counts := map[rune]int{}
	for _, r := range cleaned {
		switch r {
		case 'x', 'p', 'v':
			counts[r]++
		default:
			return false
		}
	}
	return counts['x'] == 2 && counts['p'] == 2 && counts['v'] == 4
}

func validSudokuPathRoot(s string) bool {
	v := strings.Trim(s, "/")
	if v == "" || strings.Contains(v, "/") {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func validateSudokuFallback(fb string, isV2 bool) error {
	if isV2 && strings.Contains(fb, "://") {
		u, err := url.Parse(fb)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("sudoku fallback URL must be a valid http or https address")
		}
		if u.Port() != "" {
			return checkSudokuFallbackPort(u.Port())
		}
		return nil
	}
	host, port, err := net.SplitHostPort(fb)
	if err != nil || host == "" {
		return fmt.Errorf("sudoku fallback must be in host:port form")
	}
	return checkSudokuFallbackPort(port)
}

func checkSudokuFallbackPort(port string) error {
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("sudoku fallback port must be between 1 and 65535")
	}
	return nil
}

func sudokuStr(m map[string]interface{}, key string) string {
	s, _ := m[key].(string)
	return s
}

func sudokuNumber(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
