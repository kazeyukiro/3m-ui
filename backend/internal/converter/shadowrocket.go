package converter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

// Shadowrocket's "Subscribe" server type natively consumes a Base64-encoded
// list of share URIs and applies its local configuration/rules on top. Feeding
// Mihomo YAML (with mihomo-only proxy fields, policy groups and rule providers)
// to Shadowrocket either fails YAML import or drops nodes it cannot map.
//
// ShadowQUIC is not supported by Shadowrocket, and TUIC v4 token-only links
// (tuic://<token>@host:port without a password) predate TUIC v5 which
// Shadowrocket implements (uuid:password). Both are skipped with a clear
// error when nothing else remains, instead of importing dead entries.
var shadowrocketURISchemes = map[string]bool{
	"ss":          true,
	"ssr":         true,
	"vmess":       true,
	"vless":       true,
	"trojan":      true,
	"hysteria2":   true,
	"hy2":         true,
	"tuic":        true,
	"anytls":      true,
	"snell":       true,
	"mieru":       true,
	"sudoku":      true,
	"trusttunnel": true,
}

// GenerateUserShadowrocketSubscription exports one ProxyUser's nodes in
// Shadowrocket's native subscription format: Base64 of newline-separated
// Shadowrocket-compatible share links. Output is always Base64 so Shadowrocket
// parses it deterministically regardless of HTML page encrypt settings.
func GenerateUserShadowrocketSubscription(db *gorm.DB, pu models.ProxyUser, req *http.Request, gen URIGenerator) ([]byte, error) {
	if db == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	if !user.IsCredentialActive(pu) {
		return nil, fmt.Errorf("user is not active")
	}
	links, err := GenerateUserShareLinks(db, pu, req, gen)
	if err != nil {
		// Reached when every bound listener failed share-URI export — for
		// example a user bound only to Naive (or HTTP/SOCKS) listeners. Those
		// protocols intentionally have no share URI; explain that clearly
		// instead of returning only the internal URI-export failure text.
		return nil, fmt.Errorf("no exportable share links for Shadowrocket (%w); protocols without a share URI such as Naive are not included in Base64 link lists, use ?target=mihomo or ?target=singbox instead", err)
	}
	out, _, err := shadowrocketSubscriptionFromLinks(links)
	return out, err
}

// GenerateAccessTokenShadowrocketSubscription exports a single-listener
// AccessToken in Shadowrocket's Base64 share-link format, matching the
// shadowrocket_link URL already advertised by the access-token API.
func GenerateAccessTokenShadowrocketSubscription(db *gorm.DB, token models.AccessToken, req *http.Request, gen URIGenerator) ([]byte, error) {
	if db == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	if gen == nil {
		return nil, fmt.Errorf("URI generator is required")
	}
	if token.ListenerID == 0 {
		return nil, fmt.Errorf("access token is not bound to a listener")
	}
	var listener models.Listener
	if err := db.First(&listener, token.ListenerID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("listener not found")
		}
		return nil, fmt.Errorf("failed to load listener: %w", err)
	}
	if !listener.Enabled {
		return nil, fmt.Errorf("listener is disabled")
	}
	host := ResolveListenerServer(config.Current(), req, listener)
	byListener, err := user.NewService(db).ActiveCredentialsByListener()
	if err != nil {
		return nil, fmt.Errorf("failed to load listener credentials: %w", err)
	}
	uris, err := listenerShareURIs(listener, host, byListener[listener.ID], gen)
	if err != nil {
		return nil, fmt.Errorf("no exportable share links for listener %q: %w (protocols without a share URI such as Naive cannot be represented in a Shadowrocket Base64 list; use ?target=mihomo instead)", listener.Name, err)
	}
	out, _, err := shadowrocketSubscriptionFromLinks(uris)
	return out, err
}

// HasShadowrocketLinks lets the subscription page offer the import action
// only when the same links can produce a non-empty subscription.
func HasShadowrocketLinks(links []string) bool {
	for _, uri := range links {
		if shadowrocketSkipReason(strings.TrimSpace(uri)) == "" {
			return true
		}
	}
	return false
}

func shadowrocketSkipReason(uri string) string {
	scheme, payload, ok := strings.Cut(uri, "://")
	if !ok || payload == "" || strings.ContainsAny(uri, "\r\n") {
		return "invalid share URI"
	}
	scheme = strings.ToLower(scheme)
	if !shadowrocketURISchemes[scheme] {
		return fmt.Sprintf("scheme %q unsupported", scheme)
	}
	if scheme == "tuic" && !isTUICv5Link(uri) {
		return "TUIC v4 token link unsupported"
	}
	return ""
}

// shadowrocketSubscriptionFromLinks filters unsupported entries, normalizes
// query parameters for Shadowrocket's parser, deduplicates display names, and
// Base64-encodes the newline-joined URI list. It also reports how many links
// were skipped.
func shadowrocketSubscriptionFromLinks(links []string) ([]byte, int, error) {
	kept := make([]string, 0, len(links))
	names := shadowrocketNames{}
	var skippedReasons []string

	for _, raw := range links {
		uri := strings.TrimSpace(raw)
		if uri == "" {
			continue
		}
		if reason := shadowrocketSkipReason(uri); reason != "" {
			skippedReasons = append(skippedReasons, reason)
			continue
		}

		norm, name := normalizeShadowrocketURI(uri, names)
		if name != "" {
			norm += "#" + url.PathEscape(names.unique(name))
		}
		kept = append(kept, norm)
	}

	if len(kept) == 0 {
		if len(skippedReasons) > 0 {
			return nil, len(skippedReasons), fmt.Errorf("no Shadowrocket-compatible share links (%d skipped: %s)", len(skippedReasons), strings.Join(dedupStrings(skippedReasons), "; "))
		}
		return nil, 0, fmt.Errorf("no exportable share links for Shadowrocket")
	}
	body := strings.Join(kept, "\n")
	return []byte(EncodeBase64([]byte(body))), len(skippedReasons), nil
}

// Both VMess ps fields and URI fragments share one display-name namespace.
// Reserve generated suffixes too, e.g. HK, HK-2, HK must become HK-3.
type shadowrocketNames map[string]int

func (names shadowrocketNames) unique(name string) string {
	candidate := name
	for names[candidate] != 0 {
		names[name]++
		candidate = name + "-" + strconv.Itoa(names[name])
	}
	names[candidate] = 1
	return candidate
}

// VMess stores its remark and TLS flags inside Base64 JSON. Preserve other
// fields (including numeric values) and leave non-JSON mirror formats alone.
func (names shadowrocketNames) vmessURI(payload, fragment string) (string, bool) {
	raw, err := decodeBase64Any(payload)
	var obj map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &obj) != nil || obj == nil {
		return "", false
	}
	var ps string
	_ = json.Unmarshal(obj["ps"], &ps)
	if fragment == "" {
		fragment = ps
	}
	changed := false
	if fragment != "" {
		if name := names.unique(fragment); name != ps {
			obj["ps"], _ = json.Marshal(name)
			changed = true
		}
	}
	if _, set := obj["skip-cert-verify"]; !set && isTruthyFlag(strings.Trim(string(obj["allowInsecure"]), `"`)) {
		obj["skip-cert-verify"] = json.RawMessage("true")
		changed = true
	}
	if !changed {
		return "vmess://" + payload, true
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return "", false
	}
	return "vmess://" + EncodeBase64(data), true
}

// isTUICv5Link reports whether a tuic:// URI carries uuid:password userinfo
// (TUIC v5) rather than a bare token (TUIC v4).
func isTUICv5Link(uri string) bool {
	rest := strings.TrimSpace(strings.SplitN(uri, "://", 2)[1])
	// Cut authority at the first path/query/fragment delimiter; credentials
	// percent-encode these characters so they never appear raw in userinfo.
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	at := strings.LastIndex(rest, "@")
	if at < 0 {
		return false
	}
	userinfo := rest[:at]
	uuid, pass, hasColon := strings.Cut(userinfo, ":")
	return hasColon && strings.TrimSpace(uuid) != "" && pass != ""
}

// normalizeShadowrocketURI returns the client URI and its decoded display
// name. Keep escaped userinfo intact for schemes already using URL credentials.
func normalizeShadowrocketURI(uri string, names shadowrocketNames) (string, string) {
	frag := ""
	if i := strings.IndexByte(uri, '#'); i >= 0 {
		rawFrag := uri[i+1:]
		uri = uri[:i]
		if decoded, err := url.PathUnescape(rawFrag); err == nil {
			frag = decoded
		} else {
			frag = rawFrag
		}
	}

	base, rawQuery, _ := strings.Cut(uri, "?")
	scheme, authority, _ := strings.Cut(base, "://")
	scheme = strings.ToLower(scheme)
	if scheme == "vmess" && rawQuery == "" {
		if vmess, ok := names.vmessURI(authority, frag); ok {
			return vmess, ""
		}
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		// Malformed query: leave untouched rather than dropping fields.
		return uri, frag
	}

	// Shadowrocket's native skip-cert-verify key is allowInsecure=1. Mirror
	// insecure / allow_insecure flags from other panels into allowInsecure so
	// self-signed / external mirror nodes don't silently reject certificates.
	if q.Get("allowInsecure") == "" {
		if isTruthyFlag(q.Get("insecure")) || isTruthyFlag(q.Get("allow_insecure")) || isTruthyFlag(q.Get("skip-cert-verify")) {
			q.Set("allowInsecure", "1")
		}
	}
	// Shadowrocket also accepts sni; fold peer (Shadowrocket .conf spelling) back
	// into sni when merging URIs that only carry peer.
	if q.Get("sni") == "" && q.Get("peer") != "" {
		q.Set("sni", q.Get("peer"))
	}

	switch scheme {
	case "ss":
		// SIP002 userinfo must not contain a literal slash: URL parsers
		// otherwise treat the remainder (including the server) as a path.
		if userinfo, server, ok := strings.Cut(authority, "@"); ok {
			if strings.ContainsAny(userinfo, "+/") {
				if decoded, err := decodeBase64Any(userinfo); err == nil {
					base = "ss://" + base64.RawURLEncoding.EncodeToString(decoded) + "@" + server
				}
			}
			if q.Has("plugin") && !strings.HasSuffix(base, "/") {
				base += "/"
			}
		}
	case "snell":
		if psk := q.Get("psk"); psk != "" {
			base = shadowrocketSnell(authority, psk, q)
		}
	case "tuic":
		if cc := q.Get("congestion_control"); cc != "" && !q.Has("congestion_controller") {
			q.Set("congestion_controller", cc)
		}
	case "hysteria2", "hy2":
		// Shadowrocket expects Mbps as plain numbers, without the unit.
		for _, key := range []string{"up", "down"} {
			if num, ok := shadowrocketMbpsNumber(q.Get(key)); ok {
				q.Set(key, num)
				q.Set(key+"mbps", num)
			}
		}
	}

	out := base
	if encoded := q.Encode(); encoded != "" {
		out += "?" + encoded
	}
	return out, frag
}

// Shadowrocket uses an SS-style method placeholder for Snell. Plain links
// encode the whole endpoint. The v5/plugin form encodes just the credentials.
func shadowrocketSnell(server, psk string, q url.Values) string {
	q.Del("psk")
	credentials := "chacha20-ietf-poly1305:" + psk
	if mode := q.Get("obfs"); mode != "" && mode != "none" {
		plugin := "obfs-local;obfs=" + mode
		if host := q.Get("obfs-host"); host != "" {
			plugin += ";obfs-host=" + host
		}
		q.Set("plugin", plugin)
		q.Del("obfs")
		q.Del("obfs-host")
	}
	if q.Get("version") == "5" || q.Has("plugin") {
		return "snell://" + base64.RawURLEncoding.EncodeToString([]byte(credentials)) + "@" + server
	}
	return "snell://" + base64.RawStdEncoding.EncodeToString([]byte(credentials+"@"+server))
}

func isTruthyFlag(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func shadowrocketMbpsNumber(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "mbps") {
		s = strings.TrimSpace(s[:len(s)-4])
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return "", false
	}
	return strconv.FormatFloat(f, 'f', -1, 64), true
}

func dedupStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
