package converter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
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
// list of share URIs and applies its local configuration/rules on top.
//
// Protocol support and URI formats are grounded in:
//   - Sub-Store producers/shadowrocket.js, producers/uri.js, parsers/index.js
//     (https://github.com/sub-store-org/Sub-Store @ 4e08f54f24795c2a9ac427ebb2da5f33837754ff)
//   - Xboard app/Protocols/Shadowrocket.php
//     (https://github.com/cedar2025/Xboard @ e074bef7026271eaa5aefca7526e62c03b217869)
//   - enfein/mieru docs/client-install.md & #267 (Shadowrocket 2.2.81+)
//     (https://github.com/enfein/mieru @ 36efbffcbc247d61136a4073d171fe0d02cb0bd0)
//
// Intentionally skipped in this Base64 URI target:
//   - naive, sudoku, trusttunnel: Shadowrocket supports NaiveProxy (2.2.30+ / 2.2.79 UoT),
//     TrustTunnel (2.2.81/2.2.82), and Sudoku (2.2.92+) per @ShadowrocketNews, and Sub-Store
//     producers/shadowrocket.js (@ 4e08f54f, since 506d8c3) allows trusttunnel in Clash YAML
//     output; however, Sub-Store producers/uri.js (@ 4e08f54f) emits none of them and no
//     verifiable Shadowrocket share-URI format exists for Base64 URI subscriptions.
//     Users needing these protocols should import ?target=mihomo (Clash YAML) or ?target=sing-box.
//   - shadowquic, tsubasa: excluded by Sub-Store producers/shadowrocket.js (@ 4e08f54f L49/L53),
//     not emitted by producers/uri.js, and no verifiable Shadowrocket support or URI spec.
//   - tuic v4 token-only links (Shadowrocket implements TUIC v5 uuid:password)
var shadowrocketURISchemes = map[string]bool{
	"ss":         true,
	"ssr":        true,
	"vmess":      true,
	"vless":      true,
	"trojan":     true,
	"hysteria":   true,
	"hysteria2":  true,
	"hy2":        true,
	"tuic":       true,
	"anytls":     true,
	"snell":      true,
	"mierus":     true,
	"mieru":      true,
	"socks":      true,
	"socks5":     true,
	"socks5+tls": true,
	"http":       true,
	"https":      true,
	"wireguard":  true,
	"wg":         true,
}

// GenerateUserShadowrocketSubscription exports one ProxyUser's nodes in
// Shadowrocket's native subscription format: Base64 of newline-separated
// Shadowrocket-compatible share links. Includes bound local listeners (with
// proxy-map conversion for Mieru and TLS HTTP/SOCKS), remote cluster mirrors,
// and external Clash/Mihomo subscription links (pu.ExternalLinks).
// Output is always Base64 so Shadowrocket parses it deterministically
// regardless of HTML page encrypt settings.
func GenerateUserShadowrocketSubscription(db *gorm.DB, pu models.ProxyUser, req *http.Request, gen URIGenerator) ([]byte, error) {
	if db == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	if gen == nil {
		return nil, fmt.Errorf("URI generator is required")
	}
	if !user.IsCredentialActive(pu) {
		return nil, fmt.Errorf("user is not active")
	}

	listeners, filtered, err := userBoundListeners(db, pu)
	if err != nil && !strings.Contains(err.Error(), "not bound") && !strings.Contains(err.Error(), "no exportable") {
		return nil, err
	}
	if err != nil {
		listeners, filtered = nil, map[uint][]user.Credential{}
	}

	cfg := config.Current()
	serverHost := ResolveServerAddress(cfg, req)
	var links []string
	var extraSkipReasons []string

	for _, listener := range listeners {
		creds := filtered[listener.ID]
		host := ResolveListenerServer(cfg, req, listener)
		if host == "" {
			host = serverHost
		}
		lLinks, lSkips := shadowrocketListenerLinks(listener, host, creds, gen)
		links = append(links, lLinks...)
		extraSkipReasons = append(extraSkipReasons, lSkips...)
	}

	// Merge remote cluster mirrors, preserving all primary and additional share
	// URIs. Fall back to ClientYAML only for mirrors without stored share URIs.
	if mirrors, mErr := loadBoundRemoteMirrors(db, pu.ID); mErr == nil && len(mirrors) > 0 {
		for _, m := range mirrors {
			mirrorCount := len(links)
			for _, raw := range appendRemoteShareURIs([]models.RemoteNodeMirror{m}, nil) {
				for line := range strings.SplitSeq(raw, "\n") {
					if line = strings.TrimSpace(line); line != "" {
						links = append(links, line)
					}
				}
			}
			if len(links) > mirrorCount {
				continue
			}
			for _, p := range proxiesFromClientYAML(m.ClientYAML, m.Name, m.RemoteServerID) {
				if u, reason := proxyMapToShadowrocketURI(p); u != "" {
					links = append(links, u)
				} else if reason != "" {
					extraSkipReasons = append(extraSkipReasons, reason)
				}
			}
		}
	}

	// Merge external Clash/Mihomo subscription links (same source as Clash/sing-box).
	if strings.TrimSpace(pu.ExternalLinks) != "" {
		extProxies, _ := mergeExternalSubscriptionLinks(pu.ExternalLinks, nil, nil)
		for _, p := range extProxies {
			if u, reason := proxyMapToShadowrocketURI(p); u != "" {
				links = append(links, u)
			} else if reason != "" {
				extraSkipReasons = append(extraSkipReasons, reason)
			}
		}
	}

	out, _, err := shadowrocketSubscriptionFromLinksWithExtraSkips(links, extraSkipReasons)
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
	links, skips := shadowrocketListenerLinks(listener, host, byListener[listener.ID], gen)
	out, _, err := shadowrocketSubscriptionFromLinksWithExtraSkips(links, skips)
	if err != nil {
		return nil, fmt.Errorf("no exportable share links for listener %q: %w", listener.Name, err)
	}
	return out, nil
}

// shadowrocketListenerLinks collects share URIs for one listener. For protocols
// whose share builder emits ClientYAML only (such as Mieru) or HTTP/SOCKS with
// TLS enabled, it falls back to converting the listener's Mihomo proxy maps.
func shadowrocketListenerLinks(listener models.Listener, host string, creds []user.Credential, gen URIGenerator) ([]string, []string) {
	proto := strings.ToLower(strings.TrimSpace(listener.Protocol))

	// HTTP / SOCKS / Mixed with TLS need https:// or socks5+tls:// from the
	// resolved proxy map because HTTPCompiler/SocksCompiler always emit plain
	// http:// and socks5:// URIs.
	if (proto == "http" || proto == "socks" || proto == "mixed") && listenerHasTLS(listener) {
		if proxies, err := listenerToProxies(listener, host, creds); err == nil && len(proxies) > 0 {
			return shadowrocketURIsFromProxyMaps(proxies)
		}
	}

	uris, err := listenerShareURIs(listener, host, creds, gen)
	if err == nil && len(uris) > 0 {
		out := make([]string, 0, len(uris))
		for _, entry := range uris {
			for line := range strings.SplitSeq(entry, "\n") {
				if line = strings.TrimSpace(line); line != "" {
					out = append(out, line)
				}
			}
		}
		return out, nil
	}

	// Fallback for protocols that export Mihomo proxy maps without a legacy
	// share URI (e.g. Mieru -> mierus://).
	if proxies, pErr := listenerToProxies(listener, host, creds); pErr == nil && len(proxies) > 0 {
		return shadowrocketURIsFromProxyMaps(proxies)
	}
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", listener.Name, err)}
	}
	return nil, []string{fmt.Sprintf("%s: empty URI export", listener.Name)}
}

func listenerHasTLS(l models.Listener) bool {
	if l.TLS || strings.TrimSpace(l.AccessSNI) != "" {
		return true
	}
	if strings.TrimSpace(l.Config) == "" {
		return false
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(l.Config), &cfg); err != nil {
		return false
	}
	cert, _ := cfg["certificate"].(string)
	key, _ := cfg["private-key"].(string)
	return strings.TrimSpace(cert) != "" && strings.TrimSpace(key) != ""
}

func shadowrocketURIsFromProxyMaps(proxies []map[string]interface{}) ([]string, []string) {
	var links, skips []string
	for _, p := range proxies {
		if u, reason := proxyMapToShadowrocketURI(p); u != "" {
			links = append(links, u)
		} else if reason != "" {
			skips = append(skips, reason)
		}
	}
	return links, skips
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

// HasUserShadowrocketExtraNodes reports whether a user has Shadowrocket-exportable
// sources not represented in GenerateUserShareLinks (e.g. Mieru listeners or
// external subscription links), so the HTML subscription page still shows the
// Shadowrocket import action without doing network I/O during page render.
func HasUserShadowrocketExtraNodes(db *gorm.DB, pu models.ProxyUser) bool {
	if strings.TrimSpace(pu.ExternalLinks) != "" {
		return true
	}
	if db == nil {
		return false
	}
	listeners, _, err := userBoundListeners(db, pu)
	if err != nil {
		return false
	}
	for _, l := range listeners {
		if strings.EqualFold(strings.TrimSpace(l.Protocol), "mieru") {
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
	if scheme == "snell" {
		if _, rawQuery, hasQ := strings.Cut(strings.SplitN(uri, "#", 2)[0], "?"); hasQ {
			if q, err := url.ParseQuery(rawQuery); err == nil {
				if vStr := strings.TrimSpace(q.Get("version")); vStr != "" {
					if v, err := strconv.Atoi(vStr); err != nil || v < 1 || v > 6 {
						return fmt.Sprintf("snell version %q unsupported", vStr)
					}
				}
				if hasSnellShadowTLSObfsConflict(q) {
					return "snell shadow-tls with obfs unsupported by Shadowrocket"
				}
			}
		}
	}
	return ""
}

func hasSnellShadowTLSObfsConflict(q url.Values) bool {
	plugin := strings.ToLower(strings.TrimSpace(q.Get("plugin")))
	hasShadowTLS := strings.Contains(plugin, "shadow-tls") || strings.TrimSpace(q.Get("shadow-tls-password")) != ""
	if !hasShadowTLS {
		return false
	}
	obfs := strings.TrimSpace(q.Get("obfs"))
	obfsHost := strings.TrimSpace(q.Get("obfs-host"))
	return (obfs != "" && !strings.EqualFold(obfs, "none")) || obfsHost != ""
}

// shadowrocketSubscriptionFromLinks filters unsupported entries, normalizes
// query parameters for Shadowrocket's parser, deduplicates display names, and
// Base64-encodes the newline-joined URI list. It also reports how many links
// were skipped.
func shadowrocketSubscriptionFromLinks(links []string) ([]byte, int, error) {
	return shadowrocketSubscriptionFromLinksWithExtraSkips(links, nil)
}

func shadowrocketSubscriptionFromLinksWithExtraSkips(links []string, extraSkips []string) ([]byte, int, error) {
	kept := make([]string, 0, len(links))
	names := shadowrocketNames{}
	skippedReasons := append([]string(nil), extraSkips...)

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
			return nil, len(skippedReasons), fmt.Errorf("no Shadowrocket-compatible share links (%d skipped: %s); use ?target=mihomo or ?target=singbox instead", len(skippedReasons), strings.Join(dedupStrings(skippedReasons), "; "))
		}
		return nil, 0, fmt.Errorf("no exportable share links for Shadowrocket")
	}
	body := strings.Join(kept, "\n")
	return []byte(EncodeBase64([]byte(body))), len(skippedReasons), nil
}

// Both VMess ps fields, Mieru profile fields, and URI fragments share one
// display-name namespace. Reserve generated suffixes too, e.g. HK, HK-2, HK
// must become HK-3.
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

// VMess stores its remark and TLS flags inside Base64 JSON for standard v2rayN
// links. When REALITY fields are present (tls="reality" or pbk set) and
// alterId is 0, convert to Xray-core's query-URI form
// (https://github.com/XTLS/Xray-core/discussions/716, Sub-Store uri.js @ 4e08f54f)
// because v2rayN JSON has no standard REALITY schema and parsers drop it.
func (names shadowrocketNames) vmessURI(payload, fragment string) (string, string, bool) {
	raw, err := decodeBase64Any(payload)
	var obj map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &obj) != nil || obj == nil {
		return "", "", false
	}
	strField := func(key string) string {
		rawVal, ok := obj[key]
		if !ok {
			return ""
		}
		var s string
		if json.Unmarshal(rawVal, &s) == nil {
			return strings.TrimSpace(s)
		}
		return strings.Trim(strings.TrimSpace(string(rawVal)), `"`)
	}

	ps := strField("ps")
	if fragment == "" {
		fragment = ps
	}

	// VMess + REALITY -> Xray query-URI format.
	tlsVal := strings.ToLower(strField("tls"))
	pbk := strField("pbk")
	if tlsVal == "reality" || pbk != "" {
		aid := strField("aid")
		if aid == "" || aid == "0" {
			add := strField("add")
			port := strField("port")
			id := strField("id")
			if add != "" && port != "" && id != "" {
				q := url.Values{}
				netw := strField("net")
				if netw == "" {
					netw = "tcp"
				}
				q.Set("type", netw)
				q.Set("security", "reality")
				if pbk != "" {
					q.Set("pbk", pbk)
				}
				if sid := strField("sid"); sid != "" {
					q.Set("sid", sid)
				}
				if sni := strField("sni"); sni != "" {
					q.Set("sni", sni)
				}
				if fp := strField("fp"); fp != "" {
					q.Set("fp", fp)
				}
				if alpn := strField("alpn"); alpn != "" {
					q.Set("alpn", alpn)
				}
				if host := strField("host"); host != "" {
					q.Set("host", host)
				}
				if path := strField("path"); path != "" {
					if netw == "grpc" {
						q.Set("serviceName", path)
					} else {
						q.Set("path", path)
					}
				}
				q.Set("allowInsecure", "1")
				base := "vmess://" + url.PathEscape(id) + "@" + joinHostPort(add, port)
				return base + "?" + q.Encode(), fragment, true
			}
		}
	}

	changed := false
	if fragment != "" {
		if name := names.unique(fragment); name != ps {
			obj["ps"], _ = json.Marshal(name)
			changed = true
		}
	}
	if _, set := obj["skip-cert-verify"]; !set && isTruthyFlag(strField("allowInsecure")) {
		obj["skip-cert-verify"] = json.RawMessage("true")
		changed = true
	}
	if !changed {
		return "vmess://" + payload, "", true
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return "", "", false
	}
	return "vmess://" + EncodeBase64(data), "", true
}

// isTUICv5Link reports whether a tuic:// URI carries uuid:password userinfo
// (TUIC v5) rather than a bare token (TUIC v4).
func isTUICv5Link(uri string) bool {
	rest := strings.TrimSpace(strings.SplitN(uri, "://", 2)[1])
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
		if vmess, vName, ok := names.vmessURI(authority, frag); ok {
			return vmess, vName
		}
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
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
	case "socks5":
		// Normalize plain socks5://[user:pass@]host:port to Shadowrocket /
		// Sub-Store URI_SOCKS format: socks://[base64(user:pass)@]host:port
		// (Sub-Store producers/uri.js:842 @ 4e08f54f).
		if userinfo, server, ok := strings.Cut(authority, "@"); ok {
			u, p, _ := strings.Cut(userinfo, ":")
			if du, err := url.PathUnescape(u); err == nil {
				u = du
			}
			if dp, err := url.PathUnescape(p); err == nil {
				p = dp
			}
			if u != "" || p != "" {
				encoded := url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(u + ":" + p)))
				base = "socks://" + encoded + "@" + server
			} else {
				base = "socks://" + server
			}
		} else {
			base = "socks://" + authority
		}
	case "mieru":
		// 3m-ui's legacy ClientURIs emits mieru://user:pass@host:port?transport=TCP#name.
		// Normalize it to the official Mieru simple sharing link (mierus://) per
		// enfein/mieru docs/client-install.md @ 36efbffc & Sub-Store uri.js:1575.
		// Leave base64 protobuf mieru://<payload> links (no '@') untouched.
		if userinfo, hostPort, ok := strings.Cut(authority, "@"); ok {
			host, port, err := net.SplitHostPort(hostPort)
			if err == nil && host != "" && port != "" {
				if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
					host = "[" + host + "]"
				}
				base = "mierus://" + userinfo + "@" + host
				q.Set("port", port)
				proto := strings.ToUpper(firstNonEmpty(q.Get("protocol"), q.Get("transport"), "TCP"))
				q.Set("protocol", proto)
				q.Del("transport")
				profile := firstNonEmpty(q.Get("profile"), frag, host)
				q.Set("profile", names.unique(profile))
				frag = ""
			}
		}
	case "mierus":
		// Official Mieru simple sharing link uses profile= for the node name
		// rather than a #fragment (enfein/mieru docs/client-install.md @ 36efbffc).
		profile := strings.TrimSpace(q.Get("profile"))
		if profile == "" {
			profile = frag
		}
		if profile != "" {
			q.Set("profile", names.unique(profile))
		}
		frag = ""
	case "vmess":
		// Shadowrocket-style vmess://base64(cipher:uuid@host:port)?remarks=...
		if r := strings.TrimSpace(q.Get("remarks")); r != "" && frag == "" {
			q.Set("remarks", names.unique(r))
		} else if r := strings.TrimSpace(q.Get("remark")); r != "" && frag == "" {
			q.Set("remark", names.unique(r))
		}
	}

	out := base
	if encoded := q.Encode(); encoded != "" {
		out += "?" + encoded
	}
	return out, frag
}

// proxyMapToShadowrocketURI converts a Mihomo/Clash proxy map (from local
// listeners without legacy share URIs, remote YAML mirrors, or external
// subscriptions) into a Shadowrocket-compatible share URI.
// Returns (uri, "") on success or ("", skipReason) when unsupported/invalid.
func proxyMapToShadowrocketURI(p map[string]interface{}) (string, string) {
	typ := strings.ToLower(strings.TrimSpace(mapStr(p, "type")))
	if typ == "" {
		return "", "missing proxy type"
	}
	name := strings.TrimSpace(mapStr(p, "name"))
	server := strings.TrimSpace(mapStr(p, "server"))
	port := strings.TrimSpace(mapPort(p["port"]))

	switch typ {
	case "naive", "sudoku", "trusttunnel":
		return "", fmt.Sprintf("protocol %q has no verified Shadowrocket share URI (use ?target=mihomo)", typ)
	case "shadowquic", "tsubasa",
		"tailscale", "openvpn", "gost-relay", "zerotier", "masque-surge", "easytier":
		return "", fmt.Sprintf("protocol %q unsupported by Shadowrocket URI subscription", typ)
	}

	if server == "" {
		return "", fmt.Sprintf("%s missing server", typ)
	}

	switch typ {
	case "vless":
		return proxyMapVLESSOrVMessRealityURI("vless", p, name, server, port)
	case "vmess":
		return proxyMapVMessURI(p, name, server, port)
	case "trojan":
		return proxyMapTrojanURI(p, name, server, port)
	case "ss", "shadowsocks":
		return proxyMapSSURI(p, name, server, port)
	case "ssr":
		return proxyMapSSRURI(p, name, server, port)
	case "hysteria2", "hy2":
		return proxyMapHysteria2URI(p, name, server, port)
	case "hysteria":
		return proxyMapHysteria1URI(p, name, server, port)
	case "tuic":
		return proxyMapTUICURI(p, name, server, port)
	case "anytls":
		return proxyMapAnyTLSURI(p, name, server, port)
	case "snell":
		return proxyMapSnellURI(p, name, server, port)
	case "mieru":
		return proxyMapMieruURI(p, name, server, port)
	case "socks5", "socks":
		return proxyMapSocksURI(p, name, server, port)
	case "http":
		return proxyMapHTTPURI(p, name, server, port)
	case "wireguard":
		return proxyMapWireGuardURI(p, name, server, port)
	default:
		return "", fmt.Sprintf("protocol %q unsupported by Shadowrocket", typ)
	}
}

func proxyMapVLESSOrVMessRealityURI(scheme string, p map[string]interface{}, name, server, port string) (string, string) {
	uuid := strings.TrimSpace(mapStr(p, "uuid"))
	if uuid == "" || port == "" {
		return "", fmt.Sprintf("%s missing uuid or port", scheme)
	}
	q := url.Values{}
	netw := strings.ToLower(strings.TrimSpace(mapStr(p, "network")))
	if netw == "" {
		netw = "tcp"
	}
	applyProxyMapTransportQuery(q, p, netw)

	if ro, ok := p["reality-opts"].(map[string]interface{}); ok && len(ro) > 0 {
		q.Set("security", "reality")
		if pbk := strings.TrimSpace(mapStr(ro, "public-key")); pbk != "" {
			q.Set("pbk", pbk)
		}
		if sid := strings.TrimSpace(mapStr(ro, "short-id")); sid != "" {
			q.Set("sid", sid)
		}
		if spx := strings.TrimSpace(mapStr(ro, "_spider-x")); spx != "" {
			q.Set("spx", spx)
		}
	} else if mapBool(p, "tls") {
		q.Set("security", "tls")
	} else {
		q.Set("security", "none")
	}

	if sni := firstNonEmpty(mapStr(p, "servername"), mapStr(p, "sni")); sni != "" {
		q.Set("sni", sni)
	}
	if fp := strings.TrimSpace(mapStr(p, "client-fingerprint")); fp != "" {
		q.Set("fp", fp)
	}
	if flow := strings.TrimSpace(mapStr(p, "flow")); flow != "" && scheme == "vless" {
		q.Set("flow", flow)
	}
	if enc := strings.TrimSpace(mapStr(p, "encryption")); enc != "" && scheme == "vless" {
		q.Set("encryption", enc)
	}
	if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
		q.Set("alpn", alpn)
	}
	if mapBool(p, "skip-cert-verify") {
		q.Set("allowInsecure", "1")
	}
	if mapBool(p, "tfo") {
		q.Set("tfo", "1")
	}
	u := scheme + "://" + url.PathEscape(uuid) + "@" + joinHostPort(server, port) + "?" + q.Encode()
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapVMessURI(p map[string]interface{}, name, server, port string) (string, string) {
	uuid := strings.TrimSpace(mapStr(p, "uuid"))
	if uuid == "" || port == "" {
		return "", "vmess missing uuid or port"
	}
	if ro, ok := p["reality-opts"].(map[string]interface{}); ok && len(ro) > 0 {
		aid := mapInt(p, "alterId")
		if aid != 0 {
			return "", "vmess reality requires alterId 0"
		}
		return proxyMapVLESSOrVMessRealityURI("vmess", p, name, server, port)
	}
	obj := map[string]interface{}{
		"v":    "2",
		"ps":   name,
		"add":  server,
		"port": port,
		"id":   uuid,
		"aid":  strconv.Itoa(mapInt(p, "alterId")),
		"scy":  firstNonEmpty(mapStr(p, "cipher"), "auto"),
		"type": "none",
	}
	netw := strings.ToLower(strings.TrimSpace(mapStr(p, "network")))
	if netw == "" {
		netw = "tcp"
	}
	if netw == "ws" {
		if ws, ok := p["ws-opts"].(map[string]interface{}); ok {
			if mapBool(ws, "v2ray-http-upgrade") {
				netw = "httpupgrade"
			}
			if path := mapStr(ws, "path"); path != "" {
				obj["path"] = path
			}
			if h := mapHeaderHost(ws); h != "" {
				obj["host"] = h
			}
		}
	} else if netw == "grpc" {
		if g, ok := p["grpc-opts"].(map[string]interface{}); ok {
			if svc := mapStr(g, "grpc-service-name"); svc != "" {
				obj["path"] = svc
			}
		}
	} else if netw == "h2" {
		if h2, ok := p["h2-opts"].(map[string]interface{}); ok {
			if path := mapStr(h2, "path"); path != "" {
				obj["path"] = path
			}
			if h := mapStringSliceJoined(h2["host"]); h != "" {
				obj["host"] = h
			}
		}
	}
	obj["net"] = netw
	if mapBool(p, "tls") {
		obj["tls"] = "tls"
		if sni := firstNonEmpty(mapStr(p, "servername"), mapStr(p, "sni")); sni != "" {
			obj["sni"] = sni
		}
		if fp := mapStr(p, "client-fingerprint"); fp != "" {
			obj["fp"] = fp
		}
		if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
			obj["alpn"] = alpn
		}
		if mapBool(p, "skip-cert-verify") {
			obj["skip-cert-verify"] = true
			obj["allowInsecure"] = "1"
		}
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return "", "vmess marshal failed"
	}
	return "vmess://" + EncodeBase64(raw), ""
}

func proxyMapTrojanURI(p map[string]interface{}, name, server, port string) (string, string) {
	pass := mapStr(p, "password")
	if pass == "" || port == "" {
		return "", "trojan missing password or port"
	}
	q := url.Values{}
	netw := strings.ToLower(strings.TrimSpace(mapStr(p, "network")))
	if netw == "" {
		netw = "tcp"
	}
	applyProxyMapTransportQuery(q, p, netw)
	if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
		q.Set("sni", sni)
	}
	if fp := mapStr(p, "client-fingerprint"); fp != "" {
		q.Set("fp", fp)
	}
	if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
		q.Set("alpn", alpn)
	}
	if ro, ok := p["reality-opts"].(map[string]interface{}); ok && len(ro) > 0 {
		q.Set("security", "reality")
		if pbk := mapStr(ro, "public-key"); pbk != "" {
			q.Set("pbk", pbk)
		}
		if sid := mapStr(ro, "short-id"); sid != "" {
			q.Set("sid", sid)
		}
		if spx := mapStr(ro, "_spider-x"); spx != "" {
			q.Set("spx", spx)
		}
	}
	if mapBool(p, "skip-cert-verify") {
		q.Set("allowInsecure", "1")
	}
	u := "trojan://" + url.PathEscape(pass) + "@" + joinHostPort(server, port)
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapSSURI(p map[string]interface{}, name, server, port string) (string, string) {
	cipher := mapStr(p, "cipher")
	pass := mapStr(p, "password")
	if cipher == "" || pass == "" || port == "" {
		return "", "shadowsocks missing cipher, password or port"
	}
	userinfo := base64.RawURLEncoding.EncodeToString([]byte(cipher + ":" + pass))
	base := "ss://" + userinfo + "@" + joinHostPort(server, port)
	q := url.Values{}
	if plugin := strings.ToLower(strings.TrimSpace(mapStr(p, "plugin"))); plugin != "" {
		opts, _ := p["plugin-opts"].(map[string]interface{})
		switch plugin {
		case "obfs", "obfs-local", "simple-obfs":
			mode := firstNonEmpty(mapStr(opts, "mode"), "http")
			val := "obfs-local;obfs=" + mode
			if host := mapStr(opts, "host"); host != "" {
				val += ";obfs-host=" + host
			}
			q.Set("plugin", val)
		case "v2ray-plugin":
			mode := firstNonEmpty(mapStr(opts, "mode"), "websocket")
			val := "v2ray-plugin;mode=" + mode
			if host := mapStr(opts, "host"); host != "" {
				val += ";host=" + host
			}
			if path := mapStr(opts, "path"); path != "" {
				val += ";path=" + path
			}
			if mapBool(opts, "tls") {
				val += ";tls"
			}
			if mapBool(opts, "skip-cert-verify") {
				val += ";skip-cert-verify=true"
			}
			q.Set("plugin", val)
		case "shadow-tls":
			val := "shadow-tls"
			if host := mapStr(opts, "host"); host != "" {
				val += ";host=" + host
			}
			if pw := mapStr(opts, "password"); pw != "" {
				val += ";password=" + pw
			}
			if ver := mapStr(opts, "version"); ver != "" {
				val += ";version=" + ver
			}
			q.Set("plugin", val)
		default:
			return "", fmt.Sprintf("shadowsocks plugin %q unsupported", plugin)
		}
		base += "/"
	}
	if mapBool(p, "udp-over-tcp") {
		q.Set("uot", "1")
	}
	if mapBool(p, "tfo") {
		q.Set("tfo", "1")
	}
	u := base
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapSSRURI(p map[string]interface{}, name, server, port string) (string, string) {
	cipher := mapStr(p, "cipher")
	pass := mapStr(p, "password")
	proto := mapStr(p, "protocol")
	obfs := mapStr(p, "obfs")
	if cipher == "" || pass == "" || proto == "" || obfs == "" || port == "" {
		return "", "ssr missing required fields"
	}
	body := fmt.Sprintf("%s:%s:%s:%s:%s:%s/?remarks=%s",
		server, port, proto, cipher, obfs,
		base64.RawURLEncoding.EncodeToString([]byte(pass)),
		base64.RawURLEncoding.EncodeToString([]byte(name)),
	)
	if op := mapStr(p, "obfs-param"); op != "" {
		body += "&obfsparam=" + base64.RawURLEncoding.EncodeToString([]byte(op))
	}
	if pp := mapStr(p, "protocol-param"); pp != "" {
		body += "&protoparam=" + base64.RawURLEncoding.EncodeToString([]byte(pp))
	}
	return "ssr://" + base64.RawURLEncoding.EncodeToString([]byte(body)), ""
}

func proxyMapHysteria2URI(p map[string]interface{}, name, server, port string) (string, string) {
	pass := mapStr(p, "password")
	if pass == "" || port == "" {
		return "", "hysteria2 missing password or port"
	}
	q := url.Values{}
	if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
		q.Set("sni", sni)
	}
	if mapBool(p, "skip-cert-verify") {
		q.Set("insecure", "1")
		q.Set("allowInsecure", "1")
	}
	if obfs := mapStr(p, "obfs"); obfs != "" {
		q.Set("obfs", obfs)
		if op := mapStr(p, "obfs-password"); op != "" {
			q.Set("obfs-password", op)
		}
	}
	if up, ok := shadowrocketMbpsNumber(mapStr(p, "up")); ok {
		q.Set("up", up)
		q.Set("upmbps", up)
	}
	if down, ok := shadowrocketMbpsNumber(mapStr(p, "down")); ok {
		q.Set("down", down)
		q.Set("downmbps", down)
	}
	if mport := mapStr(p, "ports"); mport != "" {
		q.Set("mport", mport)
	}
	if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
		q.Set("alpn", alpn)
	}
	if pin := mapStr(p, "fingerprint"); pin != "" {
		q.Set("pinSHA256", pin)
	}
	if mapBool(p, "tfo") || mapBool(p, "fast-open") {
		q.Set("fastopen", "1")
	}
	u := "hysteria2://" + url.PathEscape(pass) + "@" + joinHostPort(server, port)
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapHysteria1URI(p map[string]interface{}, name, server, port string) (string, string) {
	if port == "" {
		return "", "hysteria missing port"
	}
	q := url.Values{}
	if auth := firstNonEmpty(mapStr(p, "auth-str"), mapStr(p, "auth_str"), mapStr(p, "auth")); auth != "" {
		q.Set("auth", auth)
	}
	if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
		q.Set("peer", sni)
		q.Set("sni", sni)
	}
	if proto := mapStr(p, "protocol"); proto != "" {
		q.Set("protocol", proto)
	}
	if up, ok := shadowrocketMbpsNumber(mapStr(p, "up")); ok {
		q.Set("upmbps", up)
	}
	if down, ok := shadowrocketMbpsNumber(mapStr(p, "down")); ok {
		q.Set("downmbps", down)
	}
	if obfs := mapStr(p, "obfs"); obfs != "" {
		q.Set("obfs", obfs)
	}
	if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
		q.Set("alpn", alpn)
	}
	if mapBool(p, "skip-cert-verify") {
		q.Set("insecure", "1")
		q.Set("allowInsecure", "1")
	}
	u := "hysteria://" + joinHostPort(server, port)
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapTUICURI(p map[string]interface{}, name, server, port string) (string, string) {
	uuid := strings.TrimSpace(mapStr(p, "uuid"))
	pass := mapStr(p, "password")
	if uuid == "" || pass == "" {
		return "", "TUIC v4 token link unsupported"
	}
	if port == "" {
		return "", "tuic missing port"
	}
	q := url.Values{}
	if cc := mapStr(p, "congestion-controller"); cc != "" {
		q.Set("congestion_control", cc)
		q.Set("congestion_controller", cc)
	}
	if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
		q.Set("alpn", alpn)
	}
	if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
		q.Set("sni", sni)
	}
	if mode := mapStr(p, "udp-relay-mode"); mode != "" {
		q.Set("udp_relay_mode", mode)
	}
	if mapBool(p, "skip-cert-verify") {
		q.Set("allow_insecure", "1")
		q.Set("allowInsecure", "1")
	}
	u := "tuic://" + url.PathEscape(uuid) + ":" + url.PathEscape(pass) + "@" + joinHostPort(server, port)
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapAnyTLSURI(p map[string]interface{}, name, server, port string) (string, string) {
	pass := mapStr(p, "password")
	if pass == "" || port == "" {
		return "", "anytls missing password or port"
	}
	q := url.Values{}
	if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
		q.Set("sni", sni)
	}
	if fp := mapStr(p, "client-fingerprint"); fp != "" {
		q.Set("fp", fp)
	}
	if alpn := mapStringSliceJoined(p["alpn"]); alpn != "" {
		q.Set("alpn", alpn)
	}
	if mapBool(p, "skip-cert-verify") {
		q.Set("insecure", "1")
		q.Set("allowInsecure", "1")
	}
	if mapBool(p, "udp") {
		q.Set("udp", "1")
	}
	u := "anytls://" + url.PathEscape(pass) + "@" + joinHostPort(server, port)
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapSnellURI(p map[string]interface{}, name, server, port string) (string, string) {
	psk := mapStr(p, "psk")
	if psk == "" || port == "" {
		return "", "snell missing psk or port"
	}
	ver := mapInt(p, "version")
	if ver != 0 && (ver < 1 || ver > 6) {
		return "", fmt.Sprintf("snell version %d unsupported", ver)
	}
	plugin := strings.ToLower(strings.TrimSpace(mapStr(p, "plugin")))
	obfsOpts, _ := p["obfs-opts"].(map[string]interface{})
	obfsMode := mapStr(obfsOpts, "mode")
	obfsHost := mapStr(obfsOpts, "host")
	if plugin == "shadow-tls" && (obfsMode != "" || obfsHost != "") {
		return "", "snell shadow-tls with obfs unsupported by Shadowrocket"
	}
	q := url.Values{}
	q.Set("psk", psk)
	if ver > 0 {
		q.Set("version", strconv.Itoa(ver))
	}
	if obfsMode != "" {
		q.Set("obfs", obfsMode)
	}
	if obfsHost != "" {
		q.Set("obfs-host", obfsHost)
	}
	if mapBool(p, "udp") {
		q.Set("udp", "1")
	}
	u := "snell://" + joinHostPort(server, port) + "?" + q.Encode()
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

// proxyMapMieruURI builds an official Mieru simple sharing link (mierus://)
// per enfein/mieru docs/client-install.md @ 36efbffc and Sub-Store uri.js:1575.
func proxyMapMieruURI(p map[string]interface{}, name, server, port string) (string, string) {
	user := strings.TrimSpace(mapStr(p, "username"))
	pass := mapStr(p, "password")
	portVal := firstNonEmpty(mapStr(p, "port-range"), port)
	if user == "" || pass == "" || portVal == "" {
		return "", "mieru missing username, password or port"
	}
	transport := strings.ToUpper(firstNonEmpty(mapStr(p, "transport"), "TCP"))
	profile := firstNonEmpty(name, server)

	q := url.Values{}
	q.Set("port", portVal)
	q.Set("protocol", transport)
	q.Set("profile", profile)
	if mux := mapStr(p, "multiplexing"); mux != "" {
		q.Set("multiplexing", mux)
	}
	if hs := mapStr(p, "handshake-mode"); hs != "" {
		q.Set("handshake-mode", hs)
	}
	if tp := mapStr(p, "traffic-pattern"); tp != "" {
		q.Set("traffic-pattern", tp)
	}
	host := server
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return "mierus://" + url.PathEscape(user) + ":" + url.PathEscape(pass) + "@" + host + "?" + q.Encode(), ""
}

func proxyMapSocksURI(p map[string]interface{}, name, server, port string) (string, string) {
	if port == "" {
		return "", "socks5 missing port"
	}
	uName := mapStr(p, "username")
	pass := mapStr(p, "password")
	if mapBool(p, "tls") {
		auth := ""
		if uName != "" || pass != "" {
			auth = url.UserPassword(uName, pass).String() + "@"
		}
		q := url.Values{}
		if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		if fp := mapStr(p, "client-fingerprint"); fp != "" {
			q.Set("fp", fp)
		}
		if mapBool(p, "skip-cert-verify") {
			q.Set("allowInsecure", "1")
		}
		u := "socks5+tls://" + auth + joinHostPort(server, port)
		if enc := q.Encode(); enc != "" {
			u += "?" + enc
		}
		if name != "" {
			u += "#" + url.PathEscape(name)
		}
		return u, ""
	}
	// Plain SOCKS5 -> Sub-Store URI_SOCKS format: socks://[base64(user:pass)@]host:port#name
	auth := ""
	if uName != "" || pass != "" {
		auth = url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(uName+":"+pass))) + "@"
	}
	u := "socks://" + auth + joinHostPort(server, port)
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapHTTPURI(p map[string]interface{}, name, server, port string) (string, string) {
	if port == "" {
		return "", "http missing port"
	}
	scheme := "http"
	if mapBool(p, "tls") {
		scheme = "https"
	}
	uName := mapStr(p, "username")
	pass := mapStr(p, "password")
	auth := ""
	if uName != "" || pass != "" {
		auth = url.UserPassword(uName, pass).String() + "@"
	}
	q := url.Values{}
	if scheme == "https" {
		if sni := firstNonEmpty(mapStr(p, "sni"), mapStr(p, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		if fp := mapStr(p, "client-fingerprint"); fp != "" {
			q.Set("fp", fp)
		}
		if mapBool(p, "skip-cert-verify") {
			q.Set("allowInsecure", "1")
		}
	}
	u := scheme + "://" + auth + joinHostPort(server, port)
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func proxyMapWireGuardURI(p map[string]interface{}, name, server, port string) (string, string) {
	priv := mapStr(p, "private-key")
	pub := mapStr(p, "public-key")
	if priv == "" || pub == "" || port == "" {
		return "", "wireguard missing keys or port"
	}
	q := url.Values{}
	q.Set("publickey", pub)
	var addrs []string
	if ip := mapStr(p, "ip"); ip != "" {
		if !strings.Contains(ip, "/") {
			ip += "/32"
		}
		addrs = append(addrs, ip)
	}
	if ip6 := mapStr(p, "ipv6"); ip6 != "" {
		if !strings.Contains(ip6, "/") {
			ip6 += "/128"
		}
		addrs = append(addrs, ip6)
	}
	if len(addrs) > 0 {
		q.Set("address", strings.Join(addrs, ","))
	}
	if mtu := mapInt(p, "mtu"); mtu > 0 {
		q.Set("mtu", strconv.Itoa(mtu))
	}
	if mapBool(p, "udp") {
		q.Set("udp", "1")
	}
	u := "wireguard://" + url.PathEscape(priv) + "@" + joinHostPort(server, port) + "/?" + q.Encode()
	if name != "" {
		u += "#" + url.PathEscape(name)
	}
	return u, ""
}

func applyProxyMapTransportQuery(q url.Values, p map[string]interface{}, netw string) {
	switch netw {
	case "ws":
		ws, _ := p["ws-opts"].(map[string]interface{})
		if mapBool(ws, "v2ray-http-upgrade") {
			q.Set("type", "httpupgrade")
		} else {
			q.Set("type", "ws")
		}
		if path := mapStr(ws, "path"); path != "" {
			q.Set("path", path)
		}
		if h := mapHeaderHost(ws); h != "" {
			q.Set("host", h)
		}
	case "grpc":
		q.Set("type", "grpc")
		if g, ok := p["grpc-opts"].(map[string]interface{}); ok {
			if svc := mapStr(g, "grpc-service-name"); svc != "" {
				q.Set("serviceName", svc)
			}
		}
	case "h2":
		q.Set("type", "h2")
		if h2, ok := p["h2-opts"].(map[string]interface{}); ok {
			if path := mapStr(h2, "path"); path != "" {
				q.Set("path", path)
			}
			if h := mapStringSliceJoined(h2["host"]); h != "" {
				q.Set("host", h)
			}
		}
	case "xhttp":
		q.Set("type", "xhttp")
		if xh, ok := p["xhttp-opts"].(map[string]interface{}); ok {
			if path := mapStr(xh, "path"); path != "" {
				q.Set("path", path)
			}
			if h := mapStr(xh, "host"); h != "" {
				q.Set("host", h)
			}
			if mode := mapStr(xh, "mode"); mode != "" {
				q.Set("mode", mode)
			}
		}
	default:
		q.Set("type", netw)
	}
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

func joinHostPort(host, port string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host + ":" + port
	}
	return net.JoinHostPort(host, port)
}

func mapStr(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case int:
		return strconv.Itoa(s)
	case int64:
		return strconv.FormatInt(s, 10)
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func mapPort(v interface{}) string {
	if v == nil {
		return ""
	}
	switch p := v.(type) {
	case int:
		if p > 0 {
			return strconv.Itoa(p)
		}
	case int64:
		if p > 0 {
			return strconv.FormatInt(p, 10)
		}
	case float64:
		if p > 0 {
			return strconv.Itoa(int(p))
		}
	case string:
		return strings.TrimSpace(p)
	}
	return ""
}

func mapInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

func mapBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	switch v := m[key].(type) {
	case bool:
		return v
	case string:
		return isTruthyFlag(v)
	case int:
		return v != 0
	case float64:
		return v != 0
	}
	return false
}

func mapStringSliceJoined(v interface{}) string {
	if v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case []string:
		return strings.Join(s, ",")
	case []interface{}:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str := strings.TrimSpace(fmt.Sprint(item)); str != "" {
				out = append(out, str)
			}
		}
		return strings.Join(out, ",")
	}
	return ""
}

func mapHeaderHost(opts map[string]interface{}) string {
	if opts == nil {
		return ""
	}
	if headers, ok := opts["headers"].(map[string]interface{}); ok {
		if h := firstNonEmpty(mapStr(headers, "Host"), mapStr(headers, "host")); h != "" {
			return h
		}
	}
	if headers, ok := opts["headers"].(map[string]string); ok {
		if h := firstNonEmpty(headers["Host"], headers["host"]); h != "" {
			return h
		}
	}
	return mapStr(opts, "host")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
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
