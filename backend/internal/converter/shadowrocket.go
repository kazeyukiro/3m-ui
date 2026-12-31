package converter

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/protocol"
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
	links, err := clientShareLinks(db, pu, req, gen)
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
	credentials := []user.Credential{}
	if byListener, err := user.NewService(db).ActiveCredentialsByListener(); err == nil {
		credentials = byListener[listener.ID]
	}
	uris, err := gen(listener, host, credentials)
	if err != nil || len(uris) == 0 {
		pcreds := make([]protocol.UserCred, 0, len(credentials))
		for _, c := range credentials {
			pcreds = append(pcreds, protocol.UserCred{Username: c.Username, Password: c.Password, UUID: c.UUID})
		}
		if shares, ferr := protocol.ExportShareURIs(listener, host, pcreds); ferr == nil && len(shares) > 0 {
			uris = shares
			err = nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("no exportable share links for listener %q: %w (protocols without a share URI such as Naive cannot be represented in a Shadowrocket Base64 list; use ?target=mihomo instead)", listener.Name, err)
	}
	out, _, err := shadowrocketSubscriptionFromLinks(uris)
	return out, err
}

// shadowrocketSubscriptionFromLinks filters unsupported entries, normalizes
// query parameters for Shadowrocket's parser, deduplicates display names, and
// Base64-encodes the newline-joined URI list. It also reports how many links
// were skipped.
func shadowrocketSubscriptionFromLinks(links []string) ([]byte, int, error) {
	kept := make([]string, 0, len(links))
	seenNames := map[string]int{}
	var skippedReasons []string

	for _, raw := range links {
		uri := strings.TrimSpace(raw)
		if uri == "" {
			continue
		}
		scheme := strings.ToLower(strings.TrimSpace(strings.SplitN(uri, "://", 2)[0]))
		if !shadowrocketURISchemes[scheme] || !strings.Contains(uri, "://") {
			skippedReasons = append(skippedReasons, fmt.Sprintf("scheme %q unsupported", scheme))
			continue
		}
		if scheme == "tuic" && !isTUICv5Link(uri) {
			skippedReasons = append(skippedReasons, "TUIC v4 token link unsupported")
			continue
		}
		if (scheme == "hysteria2" || scheme == "hy2") && shadowrocketHy2Obfs(uri) == "webrtc" {
			// No official Shadowrocket document lists webrtc obfuscation.
			// Passing the link through would hand the client an obfs value it
			// does not document.
			skippedReasons = append(skippedReasons, "Hysteria2 obfs webrtc unsupported")
			continue
		}

		norm, name := normalizeShadowrocketURI(uri)
		if name != "" {
			seenNames[name]++
			if n := seenNames[name]; n > 1 {
				name = fmt.Sprintf("%s-%d", name, n)
			}
			// Replace the fragment with the (possibly deduplicated) name.
			if i := strings.LastIndex(norm, "#"); i >= 0 {
				norm = norm[:i]
			}
			norm += "#" + url.PathEscape(name)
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

// normalizeShadowrocketURI adjusts query parameters while leaving userinfo and
// host:port byte-for-byte intact (so credential escaping is never rewritten).
// It returns the normalized URI and its decoded display name (without #).
func normalizeShadowrocketURI(uri string) (string, string) {
	frag := ""
	if i := strings.LastIndex(uri, "#"); i >= 0 {
		rawFrag := uri[i+1:]
		uri = uri[:i]
		if decoded, err := url.PathUnescape(rawFrag); err == nil {
			frag = decoded
		} else {
			frag = rawFrag
		}
	}

	scheme := strings.ToLower(strings.TrimSpace(strings.SplitN(uri, "://", 2)[0]))
	base := uri
	rawQuery := ""
	if i := strings.Index(base, "?"); i >= 0 {
		rawQuery = base[i+1:]
		base = base[:i]
	}

	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		// Malformed query: leave untouched rather than dropping fields.
		out := base
		if rawQuery != "" {
			out += "?" + rawQuery
		}
		return out, frag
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

	// Hysteria2: panel URIs often carry up/down as "100 Mbps". Shadowrocket's
	// bandwidth fields are plain Mbps numbers (upmbps / downmbps in .conf and
	// up / down in share links). Emit clean numeric up/down plus upmbps/downmbps.
	if scheme == "hysteria2" || scheme == "hy2" {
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

func shadowrocketHy2Obfs(uri string) string {
	parsed, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parsed.Query().Get("obfs")))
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
