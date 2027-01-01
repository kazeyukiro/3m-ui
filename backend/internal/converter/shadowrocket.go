package converter

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/export"
	"github.com/kazeyukiro/3m-ui/backend/internal/protocol"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// Shadowrocket's "Subscribe" server type natively consumes a Clash/Mihomo
// "proxies:" YAML list and applies its own local routing rules on top.
//
// This producer mirrors Sub-Store's Shadowrocket producer line-by-line:
//   - Sub-Store backend/src/core/proxy-utils/producers/shadowrocket.js
//     (https://github.com/sub-store-org/Sub-Store @ 4e08f54f24795c2a9ac427ebb2da5f33837754ff, 2026-12-31)
//   - Sub-Store backend/src/core/proxy-utils/producers/utils.js (produceProxyListOutput,
//     restoreShadowTLSProxyOpts, supportsShadowsocksV2rayPluginMode,
//     isShadowsocksOverTls, getWireGuardAddressWithCIDR)
//   - Sub-Store backend/src/core/proxy-utils/transport-path.js (normalizeWebSocketEarlyDataPath)
//   - Sub-Store backend/src/core/proxy-utils/vmess-security.js (normalizeVmessSecurity)
//
// Protocol inclusion beyond Sub-Store's exclusion list (backed by official
// @ShadowrocketNews release notes):
//   - trusttunnel: already allowed in Sub-Store shadowrocket.js since commit 506d8c3
//     (2026-05-09); Shadowrocket 2.2.81/2.2.82 (2026-05-15).
//   - naive: supported by Shadowrocket (2.2.30+, 2.2.78, 2.2.79 adding UoT);
//     shadowrocket.js:267 already strips tls for naive.
//   - sudoku: supported by Shadowrocket 2.2.92 (2026-09-07; fixes in 2.2.93/2.2.94).
//
// Intentionally excluded (Sub-Store shadowrocket.js:42-56 without Shadowrocket
// support evidence):
//   - tsubasa, tailscale, openvpn, gost-relay, zerotier,
//     masque-surge, easytier
//   - ss v2ray-plugin modes outside [websocket, quic, http2, mkcp, grpc] (L22-30)
//   - snell versions outside 1..6 (L31-35) or shadow-tls + obfs conflict (L36-41, L318-326)
//
// Deviation from Sub-Store: shadowquic is still listed in Sub-Store
// shadowrocket.js:49 (@ 4e08f54f), but a real-device test on 2027-01-01 showed
// Shadowrocket listing the ShadowQUIC node as "SHADOWQUIC / CUBIC / NATIVE" with a passing
// latency test (102ms). The screenshot does not show the Shadowrocket build.
// ShadowQUIC is therefore emitted unchanged in the Mihomo field form.
var shadowrocketExcludedTypes = map[string]bool{
	"tsubasa":      true,
	"tailscale":    true,
	"openvpn":      true,
	"gost-relay":   true,
	"zerotier":     true,
	"masque-surge": true,
	"easytier":     true,
}

var shadowrocketSSV2rayPluginModes = map[string]bool{
	"websocket": true,
	"quic":      true,
	"http2":     true,
	"mkcp":      true,
	"grpc":      true,
}

// GenerateUserShadowrocketSubscription exports one ProxyUser's nodes in
// Shadowrocket's Clash/Mihomo YAML "proxies:" list format (matching Sub-Store
// producers/shadowrocket.js @ 4e08f54f). Includes local bound listeners (with
// Naive, Sudoku, TrustTunnel, Mieru, etc.), remote cluster mirrors, and
// external Clash/Mihomo subscription links (pu.ExternalLinks).
func GenerateUserShadowrocketSubscription(db *gorm.DB, pu models.ProxyUser, req *http.Request) ([]byte, error) {
	allProxies, _, collectSkips, err := collectUserMihomoProxies(db, pu, req)
	if err != nil {
		return nil, err
	}
	return buildShadowrocketYAML(allProxies, collectSkips)
}

// GenerateAccessTokenShadowrocketSubscription exports a single-listener
// AccessToken in Shadowrocket's Clash/Mihomo YAML "proxies:" list format.
func GenerateAccessTokenShadowrocketSubscription(db *gorm.DB, token models.AccessToken, req *http.Request) ([]byte, error) {
	if db == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	if token.ListenerID == 0 {
		return nil, fmt.Errorf("access token is not bound to a listener")
	}
	var listener models.Listener
	if err := db.First(&listener, token.ListenerID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("listener not found")
		}
		return nil, fmt.Errorf("failed to fetch listener: %w", err)
	}
	if !listener.Enabled {
		return nil, fmt.Errorf("listener is disabled")
	}
	serverHost := ResolveListenerServer(config.Current(), req, listener)
	credentials := []user.Credential{}
	if byListener, err := user.NewService(db).ActiveCredentialsByListener(); err != nil {
		return nil, fmt.Errorf("failed to load listener credentials: %w", err)
	} else {
		credentials = byListener[listener.ID]
	}

	var skips []string
	proxies, err := listenerToProxies(listener, serverHost, credentials)
	if err != nil || len(proxies) == 0 {
		pcreds := make([]protocol.UserCred, 0, len(credentials))
		for _, c := range credentials {
			pcreds = append(pcreds, protocol.UserCred{Username: c.Username, Password: c.Password, UUID: c.UUID})
		}
		if shares, err2 := protocol.ExportShares(listener, serverHost, pcreds); err2 == nil {
			for _, sh := range shares {
				if maps := proxiesFromClientYAML(sh.ClientYAML, listener.Name, 0); len(maps) > 0 {
					proxies = append(proxies, maps...)
				}
			}
		}
		if len(proxies) == 0 {
			if err != nil {
				skips = append(skips, fmt.Sprintf("%s: %v", listener.Name, err))
			} else {
				skips = append(skips, fmt.Sprintf("%s: empty export", listener.Name))
			}
		}
	}
	if naiveListenerServesQUIC(listener) {
		for _, p := range proxies {
			p[shadowrocketNaiveQUICKey] = true
		}
	}
	return buildShadowrocketYAML(proxies, skips)
}

// HasUserShadowrocketNodes reports whether a user has at least one
// Shadowrocket-compatible local listener, remote mirror, or external
// subscription, so the built-in subscription HTML page shows or hides the
// Shadowrocket import button accurately without making external HTTP calls.
func HasUserShadowrocketNodes(db *gorm.DB, pu models.ProxyUser) bool {
	if strings.TrimSpace(pu.ExternalLinks) != "" {
		return true
	}
	if db == nil {
		return false
	}
	if listeners, _, err := userBoundListeners(db, pu); err == nil {
		for _, l := range listeners {
			if isListenerShadowrocketCompatible(l) {
				return true
			}
		}
	}
	if mirrors, err := loadBoundRemoteMirrors(db, pu.ID); err == nil {
		for _, m := range mirrors {
			for _, p := range proxiesFromClientYAML(m.ClientYAML, m.Name, m.RemoteServerID) {
				if shadowrocketProxyFilterReason(p) == "" {
					return true
				}
			}
		}
	}
	return false
}

func isListenerShadowrocketCompatible(l models.Listener) bool {
	proto := strings.ToLower(strings.TrimSpace(l.Protocol))
	if proto == "" {
		proto = strings.ToLower(strings.TrimSpace(l.Type))
	}
	switch proto {
	case "", "tunnel", "hysteria2-realm":
		return false
	}
	if shadowrocketExcludedTypes[proto] {
		return false
	}
	if proto == "hysteria2" {
		if opts, err := decodeOptions(l.Config); err == nil {
			if obfs, _ := opts["obfs"].(string); strings.EqualFold(strings.TrimSpace(obfs), "webrtc") {
				return false
			}
		}
	}
	return true
}

// buildShadowrocketYAML filters and transforms Mihomo proxy maps according to
// Sub-Store producers/shadowrocket.js @ 4e08f54f and serializes a "proxies:"
// YAML document. Returns an error (mapped to HTTP 422) when no compatible
// proxies remain.
func buildShadowrocketYAML(rawProxies []map[string]interface{}, extraSkips []string) ([]byte, error) {
	out := make([]map[string]interface{}, 0, len(rawProxies))
	skips := append([]string(nil), extraSkips...)
	usedNames := map[string]bool{}

	for _, raw := range rawProxies {
		if reason := shadowrocketProxyFilterReason(raw); reason != "" {
			name := strings.TrimSpace(srMapStr(raw, "name"))
			if name != "" {
				skips = append(skips, fmt.Sprintf("%s: %s", name, reason))
			} else {
				skips = append(skips, reason)
			}
			continue
		}
		p := deepCloneMap(raw)
		transformShadowrocketProxy(p)
		if name := strings.TrimSpace(srMapStr(p, "name")); name != "" {
			p["name"] = uniqueShadowrocketName(name, usedNames)
		}
		out = append(out, p)
	}

	if len(out) == 0 {
		if len(skips) > 0 {
			return nil, fmt.Errorf("no Shadowrocket-compatible nodes (%s)", strings.Join(skips, "; "))
		}
		return nil, fmt.Errorf("no Shadowrocket-compatible nodes")
	}

	// Sub-Store produceProxyListOutput (utils.js:256-288) wraps only "proxies:"
	// so Shadowrocket preserves its own local routing rules and config.
	return yaml.Marshal(map[string]interface{}{"proxies": out})
}

func uniqueShadowrocketName(base string, used map[string]bool) string {
	if !used[base] {
		used[base] = true
		return base
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

// shadowrocketProxyFilterReason mirrors Sub-Store shadowrocket.js:20-56,
// keeping naive and sudoku enabled per @ShadowrocketNews client support and
// shadowquic enabled per the 2027-01-01 real-device Shadowrocket test.
func shadowrocketProxyFilterReason(p map[string]interface{}) string {
	typ := strings.ToLower(strings.TrimSpace(srMapStr(p, "type")))
	if typ == "" {
		return "missing proxy type"
	}
	if shadowrocketExcludedTypes[typ] {
		return fmt.Sprintf("protocol %q unsupported by Shadowrocket (use ?target=mihomo)", typ)
	}
	// Hysteria2 obfs=webrtc is a Mihomo Alpha obfuscator. Neither Sub-Store
	// producers/shadowrocket.js @ 4e08f54f nor the @ShadowrocketNews release
	// notes document it for Shadowrocket, so skip the node instead of handing
	// the client an obfs value it may not understand.
	if typ == "hysteria2" && strings.EqualFold(strings.TrimSpace(srMapStr(p, "obfs")), "webrtc") {
		return "Hysteria2 obfs webrtc unsupported by Shadowrocket (use ?target=mihomo)"
	}
	// shadowrocket.js:22-30: supportsShadowsocksV2rayPluginMode
	if typ == "ss" && strings.EqualFold(strings.TrimSpace(srMapStr(p, "plugin")), "v2ray-plugin") {
		if po, ok := p["plugin-opts"].(map[string]interface{}); ok {
			mode := strings.ToLower(strings.TrimSpace(srMapStr(po, "mode")))
			if !shadowrocketSSV2rayPluginModes[mode] {
				return fmt.Sprintf("shadowsocks v2ray-plugin mode %q unsupported by Shadowrocket", mode)
			}
		} else {
			return "shadowsocks v2ray-plugin missing mode"
		}
	}
	// shadowrocket.js:31-35: snell version 1..6
	if typ == "snell" {
		v, ok := srMapInt(p, "version")
		if ok && (v < 1 || v > 6) {
			return fmt.Sprintf("snell version %d unsupported by Shadowrocket", v)
		}
		// shadowrocket.js:36-41, L318-326: snell shadow-tls + obfs conflict
		if hasShadowrocketSnellShadowTLSObfsConflict(p) {
			return "snell shadow-tls with obfs unsupported by Shadowrocket"
		}
	}
	return ""
}

func hasShadowrocketSnellShadowTLSObfsConflict(p map[string]interface{}) bool {
	if !strings.EqualFold(strings.TrimSpace(srMapStr(p, "type")), "snell") {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(srMapStr(p, "plugin")), "shadow-tls") {
		return false
	}
	oo, ok := p["obfs-opts"].(map[string]interface{})
	if !ok {
		return false
	}
	return srIsPresent(oo, "mode") || srIsPresent(oo, "host") || srIsPresent(oo, "path")
}

// transformShadowrocketProxy applies every per-type and common field transform
// from Sub-Store producers/shadowrocket.js:65-311 and produceProxyListOutput
// (producers/utils.js:262-268).
func transformShadowrocketProxy(p map[string]interface{}) {
	// L65: restoreShadowTLSProxyOpts
	restoreShadowTLSProxyOpts(p)

	typ := strings.ToLower(strings.TrimSpace(srMapStr(p, "type")))
	switch typ {
	case "vmess":
		// L67-82
		if srIsPresent(p, "aead") {
			if srMapBool(p, "aead") {
				p["alterId"] = 0
			}
			delete(p, "aead")
		}
		if srIsPresent(p, "sni") {
			p["servername"] = p["sni"]
			delete(p, "sni")
		}
		p["cipher"] = normalizeVmessSecurity(srMapStr(p, "cipher"))

	case "tuic":
		// L83-104
		if srIsPresent(p, "alpn") {
			p["alpn"] = srEnsureSlice(p["alpn"])
		}
		if srIsPresent(p, "tfo") && !srIsPresent(p, "fast-open") {
			p["fast-open"] = p["tfo"]
		}
		if strings.TrimSpace(srMapStr(p, "token")) == "" && !srIsPresent(p, "version") {
			p["version"] = 5
		}

	case "hysteria":
		// L105-123
		if srIsPresent(p, "auth_str") && !srIsPresent(p, "auth-str") {
			p["auth-str"] = p["auth_str"]
		}
		if srIsPresent(p, "alpn") {
			p["alpn"] = srEnsureSlice(p["alpn"])
		}
		if srIsPresent(p, "tfo") && !srIsPresent(p, "fast-open") {
			p["fast-open"] = p["tfo"]
		}

	case "hysteria2":
		// L124-140
		if srIsPresent(p, "alpn") {
			p["alpn"] = srEnsureSlice(p["alpn"])
		}
		if srIsPresent(p, "tfo") && !srIsPresent(p, "fast-open") {
			p["fast-open"] = p["tfo"]
		}

	case "wireguard":
		// L141-150
		if ka := srFirstNonNil(p["keepalive"], p["persistent-keepalive"]); ka != nil {
			p["keepalive"] = ka
			p["persistent-keepalive"] = ka
		}
		if psk := srFirstNonNil(p["preshared-key"], p["pre-shared-key"]); psk != nil {
			p["preshared-key"] = psk
			p["pre-shared-key"] = psk
		}
		if ip := getWireGuardAddressWithCIDR(p, "ip", "ip-cidr", 32); ip != "" {
			p["ip"] = ip
		} else {
			delete(p, "ip")
		}
		if ip6 := getWireGuardAddressWithCIDR(p, "ipv6", "ipv6-cidr", 128); ip6 != "" {
			p["ipv6"] = ip6
		} else {
			delete(p, "ipv6")
		}

	case "snell":
		// L150-166
		if v, ok := srMapInt(p, "version"); ok && v < 3 {
			delete(p, "udp")
		}
		if strings.EqualFold(strings.TrimSpace(srMapStr(p, "plugin")), "shadow-tls") {
			if po, ok := p["plugin-opts"].(map[string]interface{}); ok {
				oo := map[string]interface{}{
					"mode":     "shadow-tls",
					"host":     po["host"],
					"password": po["password"],
					"version":  po["version"],
				}
				if srIsPresent(po, "alpn") {
					oo["alpn"] = po["alpn"]
				}
				p["obfs-opts"] = oo
				delete(p, "plugin")
				delete(p, "plugin-opts")
			}
		}

	case "vless":
		// L167-171
		if srIsPresent(p, "sni") {
			p["servername"] = p["sni"]
			delete(p, "sni")
		}

	case "ss":
		// L172-179
		if isShadowsocksOverTLS(p) && srIsPresent(p, "sni") {
			p["servername"] = p["sni"]
		}

	case "anytls":
		// L180-187
		if reuse, exists := p["reuse"]; exists && reuse != nil && !srMapBool(p, "reuse") {
			p["disable-reuse"] = true
			delete(p, "reuse")
		}
	}

	netType := strings.ToLower(strings.TrimSpace(srMapStr(p, "network")))

	// L189-207: vmess/vless network == http
	if (typ == "vmess" || typ == "vless") && netType == "http" {
		if ho, ok := p["http-opts"].(map[string]interface{}); ok {
			if srIsPresent(ho, "path") {
				ho["path"] = srEnsureSlice(ho["path"])
			}
			if hdrs, ok := ho["headers"].(map[string]interface{}); ok && srIsPresent(hdrs, "Host") {
				hdrs["Host"] = srEnsureSlice(hdrs["Host"])
			}
		}
	}

	// L208-243: vmess/vless network == h2
	if (typ == "vmess" || typ == "vless") && netType == "h2" {
		if h2o, ok := p["h2-opts"].(map[string]interface{}); ok {
			if pathSlice, ok := srAsSlice(h2o["path"]); ok && len(pathSlice) > 0 {
				h2o["path"] = pathSlice[0]
			}
			var hostVal interface{}
			if srIsPresent(h2o, "host") {
				hostVal = h2o["host"]
			} else if hdrs, ok := h2o["headers"].(map[string]interface{}); ok {
				if srIsPresent(hdrs, "host") {
					hostVal = hdrs["host"]
				} else if srIsPresent(hdrs, "Host") {
					hostVal = hdrs["Host"]
				}
			}
			if hostVal != nil {
				h2o["host"] = srEnsureSlice(hostVal)
			}
			if hdrs, ok := h2o["headers"].(map[string]interface{}); ok {
				delete(hdrs, "host")
				delete(hdrs, "Host")
				if len(hdrs) == 0 {
					delete(h2o, "headers")
				}
			}
		}
	}

	// L244-251: network == ws
	if netType == "ws" {
		wso, ok := p["ws-opts"].(map[string]interface{})
		if !ok || wso == nil {
			wso = map[string]interface{}{}
			p["ws-opts"] = wso
		}
		if strings.TrimSpace(srMapStr(wso, "path")) == "" {
			wso["path"] = "/"
		}
		normalizeWebSocketEarlyDataPath(wso)
		// L300-302: deleteHttpUpgradeEarlyDataMetadata
		delete(wso, "_v2ray-http-upgrade-ed")
	}

	// L253-259: plugin-opts.tls skip-cert-verify propagation
	if po, ok := p["plugin-opts"].(map[string]interface{}); ok && srMapBool(po, "tls") {
		if srIsPresent(p, "skip-cert-verify") {
			po["skip-cert-verify"] = srMapBool(po, "skip-cert-verify") || srMapBool(p, "skip-cert-verify")
		}
	}

	// L260-272: delete tls for inherently-TLS protocols (incl. trusttunnel & naive)
	switch typ {
	case "trojan", "tuic", "hysteria", "hysteria2", "juicity", "anytls", "trusttunnel", "naive":
		delete(p, "tls")
	}

	// L274-277: tls-fingerprint -> fingerprint
	if srIsPresent(p, "tls-fingerprint") {
		p["fingerprint"] = p["tls-fingerprint"]
	}
	delete(p, "tls-fingerprint")

	// L279-282: underlying-proxy -> dialer-proxy
	if srIsPresent(p, "underlying-proxy") {
		p["dialer-proxy"] = p["underlying-proxy"]
	}
	delete(p, "underlying-proxy")

	// L284-286: non-bool tls cleanup
	if tlsVal, exists := p["tls"]; exists {
		if _, isBool := tlsVal.(bool); !isBool {
			delete(p, "tls")
		}
	}

	// L287-293 & utils.js:262-268: strip metadata keys and ecn
	for _, k := range []string{
		"subName", "collectionName", "id", "resolved", "no-resolve",
		"ip-cidr", "ipv6-cidr", "ecn",
	} {
		delete(p, k)
	}

	// Shadowrocket-only Naive HTTP/3 selection.
	// Sub-Store README @ 4e08f54f: "For NaiveProxy (type: naive), use
	// protocol: quic or quic: true to select HTTP/3. HTTPS is the default.
	// If both fields are present, protocol takes precedence."
	// getNaiveProtocol (backend/src/core/proxy-utils/naive.js) reads protocol
	// first, then treats quic true/1/'1'/'true'/'on' as quic.
	// clashmeta writes protocol; stash writes boolean quic. Shadowrocket's
	// own field is not published, so emit both when the source inbound serves QUIC.
	applyShadowrocketNaiveQUIC(p)

	// L294-299: strip nil values and underscore-prefixed internal keys
	for k, v := range p {
		if v == nil || strings.HasPrefix(k, "_") {
			delete(p, k)
		}
	}

	// L304-310: grpc internal metadata cleanup
	if netType == "grpc" {
		if goOpts, ok := p["grpc-opts"].(map[string]interface{}); ok {
			delete(goOpts, "_grpc-type")
			delete(goOpts, "_grpc-authority")
		}
	}
}

func restoreShadowTLSProxyOpts(p map[string]interface{}) {
	typ := strings.ToLower(strings.TrimSpace(srMapStr(p, "type")))
	switch typ {
	case "vmess", "vless", "trojan", "anytls":
		if enabled := restoreShadowTLSOpts(p, "sni"); enabled && (typ == "vmess" || typ == "vless") {
			p["tls"] = true
		}
	}
	if typ == "vless" && strings.EqualFold(strings.TrimSpace(srMapStr(p, "network")), "xhttp") {
		if xo, ok := p["xhttp-opts"].(map[string]interface{}); ok {
			if ds, ok := xo["download-settings"].(map[string]interface{}); ok {
				if restoreShadowTLSOpts(ds, "servername") {
					ds["tls"] = true
				}
			}
		}
	}
}

func restoreShadowTLSOpts(target map[string]interface{}, serverNameKey string) bool {
	if !strings.EqualFold(strings.TrimSpace(srMapStr(target, "plugin")), "shadow-tls") {
		return false
	}
	opts, ok := target["plugin-opts"].(map[string]interface{})
	if !ok || opts == nil {
		return false
	}
	ver, hasVer := srMapInt(opts, "version")
	enabled := strings.TrimSpace(srMapStr(opts, "password")) != "" || (hasVer && ver != 0)
	target["shadow-tls-opts"] = map[string]interface{}{
		"password": opts["password"],
		"version":  opts["version"],
	}
	if srIsPresent(opts, "host") {
		target[serverNameKey] = opts["host"]
	}
	if srIsPresent(opts, "alpn") {
		target["alpn"] = opts["alpn"]
	}
	delete(target, "plugin")
	delete(target, "plugin-opts")
	return enabled
}

func isShadowsocksOverTLS(p map[string]interface{}) bool {
	if !strings.EqualFold(strings.TrimSpace(srMapStr(p, "type")), "ss") {
		return false
	}
	if !srMapBool(p, "tls") || srIsPresent(p, "plugin") {
		return false
	}
	netType := strings.ToLower(strings.TrimSpace(srMapStr(p, "network")))
	return netType == "" || netType == "tcp"
}

func normalizeVmessSecurity(cipher string) string {
	c := strings.ToLower(strings.TrimSpace(cipher))
	switch c {
	case "auto", "none", "zero", "aes-128-gcm", "chacha20-poly1305":
		return c
	case "chacha20-ietf-poly1305":
		return "chacha20-poly1305"
	default:
		return "auto"
	}
}

func getWireGuardAddressWithCIDR(p map[string]interface{}, addrKey, cidrKey string, defaultCIDR int) string {
	raw := strings.TrimSpace(srMapStr(p, addrKey))
	if raw == "" {
		return ""
	}
	host := raw
	var inlineCIDR int
	hasInline := false
	if idx := strings.LastIndex(raw, "/"); idx != -1 {
		host = strings.TrimSpace(raw[:idx])
		if n, err := strconv.Atoi(strings.TrimSpace(raw[idx+1:])); err == nil && n >= 0 && n <= defaultCIDR {
			inlineCIDR = n
			hasInline = true
		}
	}
	if host == "" {
		return ""
	}
	cidr := defaultCIDR
	if n, ok := srMapInt(p, cidrKey); ok && n >= 0 && n <= defaultCIDR {
		cidr = n
	} else if hasInline {
		cidr = inlineCIDR
	}
	return fmt.Sprintf("%s/%d", host, cidr)
}

func normalizeWebSocketEarlyDataPath(wso map[string]interface{}) {
	rawPath := srMapStr(wso, "path")
	qIdx := strings.Index(rawPath, "?")
	if qIdx == -1 {
		if srMapBool(wso, "v2ray-http-upgrade") {
			delete(wso, "early-data-header-name")
			delete(wso, "max-early-data")
		}
		return
	}
	basePath := rawPath[:qIdx]
	query := rawPath[qIdx+1:]
	var kept []string
	edStr := ""
	for _, part := range strings.Split(query, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		dk, err := url.QueryUnescape(k)
		if err == nil {
			k = dk
		}
		dv, err := url.QueryUnescape(v)
		if err == nil {
			v = dv
		}
		if k == "ed" {
			if edStr == "" && v != "" {
				edStr = v
			}
			continue
		}
		kept = append(kept, part)
	}
	edNum, edErr := strconv.Atoi(edStr)
	hasValidEd := edStr != "" && edErr == nil && edNum >= 0

	stripped := basePath
	if len(kept) > 0 {
		stripped += "?" + strings.Join(kept, "&")
	}

	if srMapBool(wso, "v2ray-http-upgrade") {
		if hasValidEd {
			wso["path"] = stripped
			wso["v2ray-http-upgrade-fast-open"] = true
		}
		delete(wso, "early-data-header-name")
		delete(wso, "max-early-data")
		return
	}
	if !hasValidEd {
		return
	}
	wso["path"] = stripped
	if !srIsPresent(wso, "early-data-header-name") {
		wso["early-data-header-name"] = "Sec-WebSocket-Protocol"
	}
	if !srIsPresent(wso, "max-early-data") {
		wso["max-early-data"] = edNum
	}
}

func deepCloneMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return nil
	}
	dst := make(map[string]interface{}, len(src))
	for k, v := range src {
		dst[k] = deepCloneValue(v)
	}
	return dst
}

func deepCloneValue(v interface{}) interface{} {
	switch tv := v.(type) {
	case map[string]interface{}:
		return deepCloneMap(tv)
	case []interface{}:
		out := make([]interface{}, len(tv))
		for i, item := range tv {
			out[i] = deepCloneValue(item)
		}
		return out
	case []string:
		out := make([]string, len(tv))
		copy(out, tv)
		return out
	default:
		return v
	}
}

func srIsPresent(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	return ok && v != nil
}

func srMapStr(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch tv := v.(type) {
	case string:
		return tv
	case fmt.Stringer:
		return tv.String()
	case int:
		return strconv.Itoa(tv)
	case int64:
		return strconv.FormatInt(tv, 10)
	case float64:
		return strconv.FormatFloat(tv, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(tv)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func srMapBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	switch tv := m[key].(type) {
	case bool:
		return tv
	case string:
		s := strings.ToLower(strings.TrimSpace(tv))
		return s == "true" || s == "1" || s == "yes"
	case int:
		return tv != 0
	case int64:
		return tv != 0
	case float64:
		return tv != 0
	default:
		return false
	}
}

func srMapInt(m map[string]interface{}, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	switch tv := m[key].(type) {
	case int:
		return tv, true
	case int64:
		return int(tv), true
	case uint:
		return int(tv), true
	case float64:
		return int(tv), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(tv))
		return n, err == nil
	default:
		return 0, false
	}
}

func srAsSlice(v interface{}) ([]interface{}, bool) {
	switch tv := v.(type) {
	case []interface{}:
		return tv, true
	case []string:
		out := make([]interface{}, len(tv))
		for i, s := range tv {
			out[i] = s
		}
		return out, true
	default:
		return nil, false
	}
}

func srEnsureSlice(v interface{}) []interface{} {
	if s, ok := srAsSlice(v); ok {
		return s
	}
	return []interface{}{v}
}

func srFirstNonNil(a, b interface{}) interface{} {
	if a != nil {
		return a
	}
	return b
}

// shadowrocketNaiveQUICKey marks a local Naive proxy whose listener enables UDP
// (QUIC / HTTP/3) and has a certificate. The mihomo map itself omits protocol
// for tcp+udp, so the mark is taken from the listener config. It is stripped
// before Mihomo YAML is serialized and before Shadowrocket YAML is emitted.
const shadowrocketNaiveQUICKey = "_shadowrocket-naive-quic"

func naiveListenerServesQUIC(l models.Listener) bool {
	protocol := strings.ToLower(strings.TrimSpace(l.Protocol))
	if protocol == "" {
		protocol = strings.ToLower(strings.TrimSpace(l.Type))
	}
	if protocol != "naive" {
		return false
	}
	opts, err := decodeOptions(l.Config)
	if err != nil {
		return false
	}
	_, hasUDP, _ := naiveNetworksFromOpts(opts)
	if !hasUDP {
		return false
	}
	certRaw, _ := opts["certificate"].(string)
	certPEM := export.MaterializeCertPEM(certRaw, l.ID)
	return strings.Contains(certPEM, "BEGIN CERTIFICATE")
}

func stripShadowrocketNaiveQUICMarks(proxies []map[string]interface{}) {
	for _, p := range proxies {
		delete(p, shadowrocketNaiveQUICKey)
	}
}

func applyShadowrocketNaiveQUIC(p map[string]interface{}) {
	if !strings.EqualFold(strings.TrimSpace(srMapStr(p, "type")), "naive") {
		delete(p, shadowrocketNaiveQUICKey)
		return
	}
	marked, _ := p[shadowrocketNaiveQUICKey].(bool)
	proto := strings.ToLower(strings.TrimSpace(srMapStr(p, "protocol")))
	// Local udp-only / tcp+udp listeners are marked from listener config.
	// Remote mirrors and external nodes are left unchanged unless they already
	// carry protocol: quic, in which case also emit quic: true.
	if marked || proto == "quic" {
		p["protocol"] = "quic"
		p["quic"] = true
	}
	delete(p, shadowrocketNaiveQUICKey)
}
