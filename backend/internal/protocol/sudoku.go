package protocol

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/sudokukey"
	"gopkg.in/yaml.v3"
)

// SudokuCompiler compiles Sudoku inbounds against MetaCubeX/mihomo v1.19.36
// listener/inbound/sudoku.go:
// https://wiki.metacubex.one/config/inbound/listeners/sudoku/
//
//   - Upstream has no `version` field. Non-empty `users` selects v2 (tsudoku);
//     then the server `key` is the X25519 server private key and each server
//     `users[].key` is a 40-byte user credential. The panel also accepts a
//     32-byte user private key in panel `users[].key` and derives its credential
//     here, because the client needs that private key for its `key` field.
//   - Omitted or empty `users` selects v1; `key` is the shared server key and is
//     never replaced by a bound panel user's password.
type SudokuCompiler struct{}

func (SudokuCompiler) Kind() string { return "sudoku" }
func (SudokuCompiler) Capability() ProtocolCapability {
	return ProtocolCapability{Kind: "sudoku", Label: "sudoku"}
}

type sudokuUserEntry struct {
	PrivateKey string // 32-byte base64url user private key, when known
	Credential string // 40-byte base64url server credential
	Alias      string
}

func sudokuParseUsers(cfg map[string]interface{}) ([]sudokuUserEntry, error) {
	raw, ok := cfg["users"]
	if !ok || raw == nil {
		return nil, nil
	}
	rows, err := sudokuRowMaps(raw)
	if err != nil {
		return nil, err
	}
	out := make([]sudokuUserEntry, 0, len(rows))
	for i, row := range rows {
		k := strings.TrimSpace(strFrom(row, "key"))
		if k == "" {
			return nil, fmt.Errorf("sudoku users[%d].key is empty", i)
		}
		alias := strings.TrimSpace(strFrom(row, "alias"))
		switch {
		case sudokukey.IsPrivateKey(k):
			cred, err := sudokukey.Credential(k)
			if err != nil {
				return nil, err
			}
			out = append(out, sudokuUserEntry{PrivateKey: k, Credential: cred, Alias: alias})
		case sudokukey.IsCredential(k):
			// Server credential only: the client private key cannot be
			// derived back from base64url(sha256(priv)[:8] || pubkey).
			out = append(out, sudokuUserEntry{Credential: k, Alias: alias})
		default:
			return nil, fmt.Errorf("sudoku users[%d].key must be a 32-byte user private key or 40-byte user credential (base64url)", i)
		}
	}
	return out, nil
}

func sudokuRowMaps(raw interface{}) ([]map[string]interface{}, error) {
	switch list := raw.(type) {
	case []interface{}:
		out := make([]map[string]interface{}, 0, len(list))
		for i, item := range list {
			m, ok := item.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("sudoku users[%d] must be an object", i)
			}
			out = append(out, m)
		}
		return out, nil
	case []map[string]interface{}:
		return list, nil
	default:
		return nil, fmt.Errorf("sudoku users must be an array")
	}
}

func (SudokuCompiler) Compile(in CompileInput) (map[string]interface{}, error) {
	m := baseMap(in)
	copyConfigPassthrough(m, in.Config, managedKeys())
	// Upstream SudokuOption has no padding-min/padding-max fields (only
	// padding-rate in [0, 1]); never write dead fields into the core YAML.
	delete(m, "padding-min")
	delete(m, "padding-max")
	delete(m, "users")

	key := strings.TrimSpace(strFrom(in.Config, "key"))
	if key == "" {
		return nil, fmt.Errorf("sudoku inbound requires key")
	}
	m["key"] = key

	users, err := sudokuParseUsers(in.Config)
	if err != nil {
		return nil, err
	}
	if len(users) > 0 {
		if !sudokukey.IsPrivateKey(key) {
			return nil, fmt.Errorf("sudoku v2 requires a 32-byte base64url server private key in key")
		}
		// v1-only inbound fields (wiki: aead-method, table-type, custom-table(s),
		// handshake-timeout, enable-pure-downlink, legacy http-mask fields).
		for _, k := range []string{
			"aead-method", "padding-min", "padding-max", "table-type",
			"custom-table", "custom-tables", "handshake-timeout",
			"enable-pure-downlink", "disable-http-mask", "http-mask-mode", "path-root",
		} {
			delete(m, k)
		}
		serverUsers := make([]map[string]interface{}, 0, len(users))
		for _, u := range users {
			row := map[string]interface{}{"key": u.Credential}
			if u.Alias != "" {
				row["alias"] = u.Alias
			}
			serverUsers = append(serverUsers, row)
		}
		m["users"] = serverUsers
		// v2 httpmask is enabled only when the block is present and not
		// disabled, and on the server only recognizes `disable` (NewSudoku).
		if hm, ok := in.Config["httpmask"].(map[string]interface{}); ok {
			disabled, _ := hm["disable"].(bool)
			m["httpmask"] = map[string]interface{}{"disable": disabled}
		} else {
			delete(m, "httpmask")
		}
		if strings.TrimSpace(strFrom(in.Config, "udp-mode")) == "force" {
			// Upstream newV2 logs a warning and drops fallback (no TCP served).
			delete(m, "fallback")
		}
	} else {
		// udp-mode on a non-users listener is rejected by upstream NewSudoku.
		delete(m, "udp-mode")
	}
	return m, nil
}

func (SudokuCompiler) BuildShare(in ShareInput) (Share, error) {
	return sudokuBuildShare(in)
}

func sudokuBuildShare(in ShareInput) (Share, error) {
	host, port, err := shareHostPort(in.Node, "")
	if err != nil {
		return Share{}, err
	}
	cfg := in.Node.Generic
	if cfg == nil {
		cfg = map[string]interface{}{}
	}
	extras, err := sudokuClientExtrasForUser(cfg, in.User)
	if err != nil {
		return Share{}, err
	}
	p := map[string]interface{}{
		"name":   in.Node.Name,
		"type":   "sudoku",
		"server": host,
		"port":   portValue(port),
		"udp":    true,
	}
	for k, v := range extras {
		p[k] = v
	}
	raw, err := yaml.Marshal(map[string]interface{}{"proxies": []map[string]interface{}{p}})
	if err != nil {
		return Share{}, err
	}
	uris, err := SudokuShareURIs(in.Node.Name, host, port, cfg, in.User)
	if err != nil {
		return Share{}, err
	}
	uri := ""
	if len(uris) > 0 {
		uri = uris[0]
	}
	return Share{URI: uri, QRContent: uri, ClientYAML: string(raw)}, nil
}

// SudokuShareURIs builds the panel's sudoku:// share URI (upstream defines no
// standard sudoku:// link format). username selects a v2 user by alias; secret
// optionally matches a user's private key or credential directly.
func SudokuShareURIs(name, host, port string, cfg map[string]interface{}, user UserCred) ([]string, error) {
	extra, err := sudokuClientExtrasForUser(cfg, user)
	if err != nil {
		return nil, err
	}
	extras := []map[string]interface{}{extra}
	// Config-level export without a specific subscriber returns every user.
	if strings.TrimSpace(user.Username) == "" && strings.TrimSpace(user.Password) == "" {
		all, err := SudokuClientProxyExtras(cfg, "")
		if err != nil {
			return nil, err
		}
		extras = all
	}
	base := "sudoku://" + net.JoinHostPort(host, port)
	uris := make([]string, 0, len(extras))
	for i, extra := range extras {
		params := map[string]string{}
		for k, v := range extra {
			if k == "httpmask" {
				if hm, ok := v.(map[string]interface{}); ok {
					disabled, _ := hm["disable"].(bool)
					params["httpmask-disable"] = boolParam(disabled)
					if s := strings.TrimSpace(strFrom(hm, "mode")); s != "" {
						params["httpmask-mode"] = s
					}
					if s := strings.TrimSpace(strFrom(hm, "path-root")); s != "" {
						params["httpmask-path-root"] = s
					}
				}
				continue
			}
			if list, ok := v.([]interface{}); ok {
				parts := make([]string, 0, len(list))
				for _, item := range list {
					if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
						parts = append(parts, s)
					}
				}
				params[k] = strings.Join(parts, ",")
				continue
			}
			params[k] = sudokuScalarString(v)
		}
		if fallback := strings.TrimSpace(strFrom(cfg, "fallback")); fallback != "" {
			params["fallback"] = fallback
		}
		q := url.Values{}
		for k, v := range params {
			if v != "" {
				q.Set(k, v)
			}
		}
		uri := base
		if enc := q.Encode(); enc != "" {
			uri += "?" + enc
		}
		remark := name
		if len(extras) > 1 {
			remark = fmt.Sprintf("%s-%d", name, i+1)
		}
		if remark != "" {
			uri += "#" + url.PathEscape(remark)
		}
		uris = append(uris, uri)
	}
	return uris, nil
}

func boolParam(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func sudokuScalarString(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return boolParam(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return ""
	}
}

// SudokuClientProxyExtras builds client outbound options matching the live
// Sudoku listener. username selects a v2 user by `alias`; pass "" to export
// every configured v2 user (used for config-level YAML exports).
func SudokuClientProxyExtras(cfg map[string]interface{}, username string) ([]map[string]interface{}, error) {
	users, err := sudokuParseUsers(cfg)
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		ex, err := sudokuV1ClientExtra(cfg)
		if err != nil {
			return nil, err
		}
		return []map[string]interface{}{ex}, nil
	}
	serverPub, err := sudokuServerPublicKey(cfg)
	if err != nil {
		return nil, err
	}
	selected, err := selectSudokuUsers(users, username, "")
	if err != nil {
		return nil, err
	}
	out := make([]map[string]interface{}, 0, len(selected))
	for _, u := range selected {
		ex, err := sudokuV2ClientExtra(cfg, u, serverPub)
		if err != nil {
			return nil, err
		}
		out = append(out, ex)
	}
	return out, nil
}

func sudokuClientExtrasForUser(cfg map[string]interface{}, user UserCred) (map[string]interface{}, error) {
	users, err := sudokuParseUsers(cfg)
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return sudokuV1ClientExtra(cfg)
	}
	serverPub, err := sudokuServerPublicKey(cfg)
	if err != nil {
		return nil, err
	}
	selected, err := selectSudokuUsers(users, user.Username, user.Password)
	if err != nil {
		return nil, err
	}
	return sudokuV2ClientExtra(cfg, selected[0], serverPub)
}

func sudokuServerPublicKey(cfg map[string]interface{}) (string, error) {
	serverKey := strings.TrimSpace(strFrom(cfg, "key"))
	if serverKey == "" {
		return "", fmt.Errorf("sudoku listener requires key")
	}
	pub, err := sudokukey.PublicKey(serverKey)
	if err != nil {
		return "", fmt.Errorf("sudoku v2 server private key is invalid (must be 32-byte base64url PrivateKey): %w", err)
	}
	return pub, nil
}

func selectSudokuUsers(users []sudokuUserEntry, username, secret string) ([]sudokuUserEntry, error) {
	username = strings.TrimSpace(username)
	secret = strings.TrimSpace(secret)
	if secret != "" {
		for _, u := range users {
			if u.PrivateKey == secret || u.Credential == secret {
				return []sudokuUserEntry{u}, nil
			}
		}
	}
	if username != "" {
		for _, u := range users {
			if u.Alias != "" && u.Alias == username {
				return []sudokuUserEntry{u}, nil
			}
		}
		if len(users) == 1 {
			return []sudokuUserEntry{users[0]}, nil
		}
		return nil, fmt.Errorf("sudoku v2 has no users entry with alias matching panel user %q; set the user's alias to the panel username", username)
	}
	// No subscriber identity given: config-level exports include all users.
	return users, nil
}

func sudokuV2ClientExtra(cfg map[string]interface{}, u sudokuUserEntry, serverPub string) (map[string]interface{}, error) {
	if u.PrivateKey == "" {
		label := u.Alias
		if label == "" {
			label = "unnamed"
		}
		return nil, fmt.Errorf("sudoku v2 user %q only stores a server credential; fill the user private key (PrivateKey) to export client configs", label)
	}
	// Outbound v2 (upstream newSudokuV2): selected by non-empty server-key;
	// `key` is the user's private key and `server-key` the server's public key.
	extra := map[string]interface{}{
		"key":        u.PrivateKey,
		"server-key": serverPub,
	}
	if v, ok := cfg["padding-rate"]; ok && v != nil {
		extra["padding-rate"] = v
	}
	if udm := strings.TrimSpace(strFrom(cfg, "udp-mode")); udm != "" {
		extra["udp-mode"] = udm
	}
	// Server v2 runs HTTPMask only when the block exists and disable is false.
	// Client v2 also enables HTTPMask only when the block exists and is not
	// disabled, and takes disable/tls/host only.
	if hm, ok := cfg["httpmask"].(map[string]interface{}); ok {
		if disabled, _ := hm["disable"].(bool); !disabled {
			extra["httpmask"] = map[string]interface{}{"disable": false}
		}
	}
	return extra, nil
}

func sudokuV1ClientExtra(cfg map[string]interface{}) (map[string]interface{}, error) {
	serverKey := strings.TrimSpace(strFrom(cfg, "key"))
	if serverKey == "" {
		return nil, fmt.Errorf("sudoku listener requires key")
	}
	// v1 outbound fields from adapter/outbound/sudoku.go SudokuOption. Note
	// outbound `httpmask` is a block (like inbound), while the flat outbound
	// switch is `http-mask` (bool); use the block form only.
	extra := map[string]interface{}{"key": serverKey}
	for _, k := range []string{"aead-method", "table-type", "custom-table", "custom-tables", "padding-rate"} {
		if v, ok := cfg[k]; ok && v != nil {
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
				continue
			}
			extra[k] = v
		}
	}
	if b, ok := cfg["enable-pure-downlink"].(bool); ok {
		// Explicit false matters: upstream core default is true.
		extra["enable-pure-downlink"] = b
	}
	// Mirror upstream inbound httpmask precedence: top-level legacy fields
	// first, then the httpmask block overrides disable/mode/path-root.
	disable := false
	if b, ok := cfg["disable-http-mask"].(bool); ok {
		disable = b
	}
	mode := strings.TrimSpace(strFrom(cfg, "http-mask-mode"))
	pathRoot := strings.TrimSpace(strFrom(cfg, "path-root"))
	if hm, ok := cfg["httpmask"].(map[string]interface{}); ok {
		disable, _ = hm["disable"].(bool)
		if m := strings.TrimSpace(strFrom(hm, "mode")); m != "" {
			mode = m
		}
		if pr := strings.TrimSpace(strFrom(hm, "path-root")); pr != "" {
			pathRoot = pr
		}
	}
	clientHM := map[string]interface{}{"disable": disable}
	if mode != "" {
		clientHM["mode"] = mode
	}
	if pathRoot != "" {
		clientHM["path-root"] = pathRoot
	}
	extra["httpmask"] = clientHM
	return extra, nil
}
