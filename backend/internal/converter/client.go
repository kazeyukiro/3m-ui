package converter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/export"
	mihomocfg "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/netutil"
	protocolutil "github.com/kazeyukiro/3m-ui/backend/internal/protocol"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"golang.org/x/crypto/curve25519"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

func ResolveServerAddress(cfg *config.Config, req *http.Request) string {
	if envURL := os.Getenv("PUBLIC_URL"); envURL != "" {
		return cleanURLHost(envURL)
	}
	if cfg != nil && cfg.Server.PublicURL != "" {
		return cleanURLHost(cfg.Server.PublicURL)
	}
	if req != nil && req.Host != "" {
		return cleanURLHost(req.Host)
	}
	return "127.0.0.1"
}

// ResolveListenerServer prefers per-listener PublicHost (IPv4/IPv6/domain),
// then the global public URL / request host. Used for share links and client YAML.
func ResolveListenerServer(cfg *config.Config, req *http.Request, l models.Listener) string {
	if h := netutil.NormalizeHost(l.PublicHost); h != "" && !netutil.IsUnspecifiedBind(h) {
		return h
	}
	return ResolveServerAddress(cfg, req)
}

// ResolveListenerPort prefers PublicPort when set (NAT / dual-stack publish).
func ResolveListenerPort(l models.Listener) string {
	if p := strings.TrimSpace(l.PublicPort); p != "" {
		return p
	}
	return strings.TrimSpace(l.Port)
}

func cleanURLHost(raw string) string {
	u := netutil.NormalizeHost(raw)
	if u == "" || strings.ContainsAny(u, "\r\n/\\") {
		return "127.0.0.1"
	}
	return u
}

func GetSubscriptionURL(cfg *config.Config, req *http.Request, token string, target string) string {
	return config.GetSubscriptionURL(cfg, req, token, target)
}

func GenerateRawConfig(db *gorm.DB, token models.AccessToken, req *http.Request) ([]byte, error) {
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
	proxies, err := listenerToProxies(listener, serverHost, credentials)
	if err != nil {
		return nil, err
	}
	if len(proxies) == 0 {
		return nil, fmt.Errorf("listener %q has no exportable client credentials", listener.Name)
	}
	names := make([]string, 0, len(proxies))
	for _, proxy := range proxies {
		if name, ok := proxy["name"].(string); ok {
			names = append(names, name)
		}
	}
	var visual *mihomocfg.VisualConfig
	if v, err := mihomocfg.GetVisualConfig(db); err == nil {
		visual = &v
	}
	return yaml.Marshal(clientSubscriptionDocument(proxies, names, visual))
}

func listenerToProxies(l models.Listener, server string, credentials []user.Credential) ([]map[string]interface{}, error) {
	protocol := strings.ToLower(strings.TrimSpace(l.Protocol))
	if protocol == "" {
		protocol = strings.ToLower(strings.TrimSpace(l.Type))
	}
	// Panel protocol names → Mihomo proxy type names (proxies/*.md).
	exportProtocol := protocol
	switch protocol {
	case "tuic-v4", "tuic-v5":
		exportProtocol = "tuic"
	case "shadowsocks":
		// Official client type is "ss", not "shadowsocks" (listener type).
		exportProtocol = "ss"
	case "socks", "mixed":
		// Client outbound type is socks5 (proxies/socks.md). Mixed accepts SOCKS clients.
		exportProtocol = "socks5"
	}
	if !config.IsMihomoListenerProtocol(protocol) {
		return nil, fmt.Errorf("unsupported listener protocol %q", protocol)
	}
	if protocol == "hysteria2-realm" {
		return nil, fmt.Errorf("hysteria2-realm is an auxiliary realm service and has no client proxy configuration")
	}
	if protocol == "tunnel" {
		return nil, fmt.Errorf("tunnel forwards to a fixed target and has no client proxy configuration")
	}
	opts, err := decodeOptions(l.Config)
	if err != nil {
		return nil, fmt.Errorf("invalid listener config for %q: %w", l.Name, err)
	}
	// A REALITY listener without a usable key cannot produce a working client.
	// The URI builders and the panel port already reject it; degrading to plain
	// TLS here produced a proxy that silently never completes the handshake.
	if reality, ok := opts["reality-config"].(map[string]interface{}); ok {
		switch protocol {
		case "vless", "vmess", "trojan":
			if _, err := deriveRealityPublicKey(reality); err != nil {
				return nil, fmt.Errorf("listener %q: %w", l.Name, err)
			}
		}
	}

	// Listener-native auth: prefer Config when it is the source of truth.
	// TUIC v4 = token in Config; TUIC v5 = users map OR panel-bound UUID password.
	// Never let a leftover token shadow v5 users / panel credentials.
	cfgCreds := credentialsFromListenerConfig(protocol, opts)
	switch protocol {
	case "tuic-v4":
		// TUIC v4 authenticates with the token list in Config; the config is
		// the source of truth and supports multiple tokens.
		if len(cfgCreds) > 0 {
			credentials = cfgCreds
		}
	case "shadowsocks":
		// Single-secret protocols. Resolve EXACTLY like the runtime compiler
		// (protocol.resolveSingleSecret) so exports never disagree with the
		// running listener (P1-1: exported SS used the config password while
		// the runtime injected the bound user's password):
		//   config secret present → keep it
		//   config secret absent  → fall back to the subscriber's own secret
		// Resolution must not depend on the bound-user count: the export path
		// only sees the subscribing user, while the runtime sees them all.
		//
		// An explicit `users` map is the exception: `password` is then the
		// 2022 server PSK, not the client secret, so the subscriber's
		// username has to survive for ResolveSSClientPassword below.
		if _, multi := protocolutil.SSConfigUsers(opts); multi {
			if len(credentials) == 0 {
				credentials = cfgCreds
			}
			if len(credentials) > 1 {
				credentials = credentials[:1]
			}
			break
		}
		switch {
		case len(cfgCreds) > 0:
			credentials = cfgCreds
		case len(credentials) > 1:
			credentials = credentials[:1]
		}
	case "snell":
		switch {
		case len(cfgCreds) > 0:
			credentials = cfgCreds
		case len(credentials) > 1:
			credentials = credentials[:1]
		}
	case "tuic-v5":
		// Panel-bound UUID/password is what the subscription user authenticates
		// with. Config autofill UUID is only a fallback when unbound.
		// (Inbound compile merges both via asUsersMapUUID.)
		if len(credentials) == 0 {
			credentials = cfgCreds
		}
	case "tuic":
		if tuicTokenNonEmpty(opts["token"]) && !tuicConfigHasUsers(opts) {
			credentials = cfgCreds
		} else if len(credentials) == 0 {
			credentials = cfgCreds
		}
	default:
		if len(credentials) == 0 {
			credentials = cfgCreds
		}
	}
	portStr := ResolveListenerPort(l)
	// Clash/Mihomo and sing-box require an integer "port". A listener that
	// listens on a range ("10000-20000") used to be emitted as a string, which
	// made the ENTIRE subscription unparsable in Clash and silently dropped the
	// node in sing-box. Refuse to export such a node unless a concrete
	// public_port is configured.
	portNum, portErr := strconv.Atoi(portStr)
	if portErr != nil || portNum <= 0 || portNum > 65535 {
		return nil, fmt.Errorf(
			"listener %q: port %q is not a single usable port; set public_port for client export",
			l.Name, portStr,
		)
	}
	var portVal interface{} = portNum
	server = netutil.NormalizeHost(server)
	base := map[string]interface{}{"type": exportProtocol, "server": server, "port": portVal}
	if l.UDP && clientSupportsUDP(protocol) {
		base["udp"] = true
	}
	// SS has no top-level tls/sni fields — wrappers go through plugin opts.
	// ShadowQUIC / TUIC / Hysteria2 use QUIC or inherent TLS; do not emit
	// proxy "tls: true" (not in official proxies schema and confuses clients).
	switch protocol {
	case "shadowsocks", "shadowquic", "mieru", "tuic", "tuic-v4", "tuic-v5", "hysteria2", "naive", "tsubasa":
		// skip copyClientTLS (naive is inherently HTTPS/QUIC and its proxy
		// schema has no `tls` field; it uses `protocol: https|http|quic`;
		// tsubasa is an authenticated UDP transport with no TLS fields)
	default:
		copyClientTLS(base, opts)
	}
	copyTransport(base, opts)
	makeProxy := func(suffix string) map[string]interface{} {
		p := cloneMap(base)
		name := l.Name
		if suffix != "" {
			name += "-" + suffix
		}
		p["name"] = name
		return p
	}
	result := make([]map[string]interface{}, 0, max(1, len(credentials)))
	switch protocol {
	case "shadowsocks":
		p := makeProxy("")
		copyOption(p, opts, "cipher")
		// Credentials were already reduced to the single effective secret above
		// (one bound user wins; otherwise config password / first user). The
		// old "Shadowsocks can export only one password" hard error made the
		// whole node vanish from the subscription when admins bound two users.
		// Explicit multi-user listener: `password` is the server PSK (2022)
		// or empty (legacy AEAD), and the real client secret lives in
		// `users`. The subscription used to emit the server PSK alone, so a
		// 2022 node authenticated with "iPSK" instead of "iPSK:uPSK" and
		// every converted client (Loon via sub-store, Mihomo, sing-box)
		// failed the handshake while the panel's own Loon export — which
		// goes through the share URI — worked.
		//
		// The panel account password is never the SS secret: in multi-user
		// mode it must not leak into the proxy at all, otherwise a users map
		// whose keys do not equal the panel usernames exports a key that no
		// server-side account accepts.
		if _, multi := protocolutil.SSConfigUsers(opts); multi {
			username := ""
			if len(credentials) > 0 {
				username = credentials[0].Username
			}
			if pass, ok := protocolutil.ResolveSSClientPasswordForSubscription(opts, username); ok {
				p["password"] = pass
			} else if value, ok := opts["password"]; ok {
				// Ambiguous users map (several entries, none matching this
				// subscriber): keep the server PSK rather than a random key.
				p["password"] = value
			}
		} else if len(credentials) >= 1 && credentials[0].Password != "" {
			p["password"] = credentials[0].Password
		} else if value, ok := opts["password"]; ok {
			p["password"] = value
		}
		if value, ok := opts["simple-obfs"].(map[string]interface{}); ok && boolValue(value["enable"]) {
			// Listener uses simple-obfs; client proxies/ss.md uses plugin: obfs.
			// Do not pass enable:true — client plugin-opts only wants mode/host.
			p["plugin"] = "obfs"
			optsCopy := map[string]interface{}{}
			if mode, ok := value["mode"]; ok {
				optsCopy["mode"] = mode
			}
			if host, ok := value["host"]; ok {
				optsCopy["host"] = host
			}
			p["plugin-opts"] = optsCopy
		}
		applySSPluginWrappers(p, opts, firstCredentialName(credentials))
		// Optional SS client fields documented on proxies-ss wiki
		// block 0 (udp-over-tcp / udp-over-tcp-version / ip-version /
		// smux). Forward as-is when present in the listener config JSON
		// so the panel can surface them on the outbound SS proxy.
		if v, ok := opts["udp-over-tcp"].(bool); ok && v {
			p["udp-over-tcp"] = v
		}
		if v, ok := opts["udp-over-tcp-version"].(string); ok && v != "" {
			p["udp-over-tcp-version"] = v
		}
		if v, ok := opts["ip-version"].(string); ok && v != "" {
			p["ip-version"] = v
		}
		if v, ok := opts["smux"]; ok {
			p["smux"] = v
		}
		result = append(result, p)
	case "snell":
		p := makeProxy("")
		// Single-secret resolution (mirrors runtime + URI export): exactly one
		// bound user's password wins, otherwise the config psk stands.
		if len(credentials) >= 1 && credentials[0].Password != "" {
			p["psk"] = credentials[0].Password
		} else {
			copyOption(p, opts, "psk")
		}
		copyOption(p, opts, "version")
		copyOption(p, opts, "udp")
		// Snell v6 `mode` (default / unshaped / unsafe-raw) must match the
		// listener's v6 mode on the client; mihomo rejects `mode` on v1-v5.
		if toInt(opts["version"]) == 6 {
			copyOption(p, opts, "mode")
		}
		if value, ok := opts["obfs-opts"]; ok {
			p["obfs-opts"] = value
		}
		// Translate TLS-like listener wrappers (shadow-tls/res-tls/jls-config)
		// into the snell `obfs-opts` format documented in proxies/snell.md.
		// Skipped when an explicit `obfs-opts` block is already present.
		applySnellObfsOpts(p, opts, firstCredentialName(credentials))
		result = append(result, p)
	case "vmess", "vless":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for %s client export", l.Name, protocol)
		}
		for i, cred := range credentials {
			if cred.UUID == "" {
				continue
			}
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["uuid"] = cred.UUID
			copyOption(p, opts, "cipher")
			copyOption(p, opts, "packet-encoding")
			copyOption(p, opts, "global-padding")
			copyOption(p, opts, "authenticated-length")
			// encryption (client) and decryption (server) are a generated pair from
			// `mihomo generate vless-x25519` / `vless-mlkem768` — never copy decryption→encryption.
			// VLESS has an `encryption` field (xtls-rprx-vision etc.); VMess does not.
			if protocol == "vless" {
				copyOption(p, opts, "encryption")
			}
			if flow := userFieldFromOpts(opts, cred.UUID, "flow"); flow != nil {
				p["flow"] = flow
			} else {
				copyOption(p, opts, "flow")
			}
			if flow, ok := p["flow"].(string); ok && strings.Contains(strings.ToLower(flow), "vision") {
				p["tls"] = true
			}
			if alterID := userFieldFromOpts(opts, cred.UUID, "alterId"); alterID != nil {
				p["alterId"] = alterID
			} else {
				copyOption(p, opts, "alterId")
			}
			ensureVMessClientRequiredFields(protocol, p)
			applyMuxOptionAsSmux(p, opts)
			applyClientWrappers(p, opts, cred.Username)
			ensureClientAccessTLS(p, l, server, opts)
			applyClientSkipCertVerify(p, opts, server, l.ID)
			result = append(result, p)
		}
	case "trojan":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for Trojan client export", l.Name)
		}
		for i, cred := range credentials {
			// Only disambiguate when several users share the listener; a lone
			// user keeps the plain panel name so YAML / URI / sing-box exports
			// all show the same node name (P2-1).
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["password"] = cred.Password
			for _, key := range []string{"sni", "alpn", "fingerprint", "client-fingerprint", "skip-cert-verify", "name-cert-verify"} {
				copyOption(p, opts, key)
			}
			// SNI fallback: listener config strips "sni" (panel-only hint).
			// If no SNI was set, use the server host as SNI so the client
			// knows which hostname to verify in the TLS certificate.
			if p["sni"] == nil && p["servername"] == nil {
				p["sni"] = server
			}
			applyMuxOptionAsSmux(p, opts)
			applyClientWrappers(p, opts, cred.Username)
			if value, ok := opts["ss-option"]; ok {
				p["ss-opts"] = value
			}
			ensureClientAccessTLS(p, l, server, opts)
			applyClientSkipCertVerify(p, opts, server, l.ID)
			result = append(result, p)
		}
	case "hysteria2":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for Hysteria 2 client export", l.Name)
		}
		for i, cred := range credentials {
			// Only disambiguate when several users share the listener; a lone
			// user keeps the plain panel name so YAML / URI / sing-box exports
			// all show the same node name (P2-1).
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["password"] = cred.Password
			for _, key := range []string{
				"up", "down", "obfs", "obfs-password", "bbr-profile",
				"alpn", "sni", "skip-cert-verify", "name-cert-verify",
				"fingerprint", "handshake-timeout",
			} {
				copyOption(p, opts, key)
			}
			// Hysteria2 wiki-documented optional fields (proxies-hysteria2
			// wiki block 0): port-hopping + obfs packet-size. Match panel
			// path (mui/protocol/hysteria2.go BuildShare + yaml:",omitempty"
			// tags) so unset listeners don't pollute client YAML with
			// zero-valued placeholders:
			//   ports                  (string e.g. "443-8443"; non-empty required)
			//   hop-interval           (int seconds, default 30 — emit only if > 0)
			//   obfs-min-packet-size   (int, gecko-only — emit only if > 0)
			//   obfs-max-packet-size   (int, gecko-only — emit only if > 0)
			if v, ok := opts["ports"].(string); ok && v != "" {
				p["ports"] = v
			}
			packetKeys := []string{"hop-interval"}
			if obfs, _ := opts["obfs"].(string); strings.EqualFold(strings.TrimSpace(obfs), "gecko") {
				packetKeys = append(packetKeys, "obfs-min-packet-size", "obfs-max-packet-size")
			}
			for _, k := range packetKeys {
				if v, ok := opts[k]; ok {
					switch n := v.(type) {
					case float64:
						if n > 0 {
							p[k] = v
						}
					case int:
						if n > 0 {
							p[k] = v
						}
					case int64:
						if n > 0 {
							p[k] = v
						}
					}
				}
			}
			// SNI fallback: use server host when not set.
			if p["alpn"] == nil {
				p["alpn"] = []string{"h3"}
			}
			ensureClientAccessTLS(p, l, server, opts)
			applyClientSkipCertVerify(p, opts, server, l.ID)
			if value, ok := opts["ech-opts"]; ok {
				p["ech-opts"] = value
			}
			result = append(result, p)
		}
	case "tuic", "tuic-v4", "tuic-v5":
		// MetaCubeX: inbound/outbound type is always "tuic".
		// v4 = token only; v5 = uuid + password. Paths must not cross.
		copyTUICOpts := func(p map[string]interface{}) {
			// Do NOT copy skip-cert-verify from server Config — that field is
			// client-side only and is decided below via certutil.
			for _, key := range []string{
				"congestion-controller", "bbr-profile", "alpn", "max-udp-relay-packet-size",
				"sni", "udp-relay-mode", "reduce-rtt", "request-timeout",
				"heartbeat-interval", "fast-open", "max-open-streams", "disable-sni",
			} {
				copyOption(p, opts, key)
			}
			if v, ok := opts["ip"].(string); ok && v != "" {
				p["ip"] = v
			}
			if v, ok := opts["name-cert-verify"].(string); ok && v != "" {
				p["name-cert-verify"] = v
			}
			if p["alpn"] == nil {
				p["alpn"] = []string{"h3"}
			}
			if p["congestion-controller"] == nil {
				p["congestion-controller"] = "bbr"
			}
			if p["udp"] == nil {
				p["udp"] = true
			}
			if p["udp-relay-mode"] == nil {
				p["udp-relay-mode"] = "native"
			}
			// SNI resolved in ensureClientAccessTLS against certificate SANs.
			ensureClientAccessTLS(p, l, server, opts)
			// Always decide last so v4 (token) and v5 (uuid) both get the flag.
			applyClientSkipCertVerify(p, opts, server, l.ID)
		}
		useToken := protocol == "tuic-v4" || (protocol == "tuic" && tuicTokenNonEmpty(opts["token"]) && !tuicConfigHasUsers(opts))
		if useToken {
			if !tuicTokenNonEmpty(opts["token"]) {
				return nil, fmt.Errorf("listener %q: tuic-v4 requires non-empty token in listener config", l.Name)
			}
			p := makeProxy("")
			p["token"] = normalizeTUICToken(opts["token"])
			copyTUICOpts(p)
			result = append(result, p)
			break
		}
		// v5 / generic with users
		emitted := 0
		for i, cred := range credentials {
			uuid := strings.TrimSpace(cred.UUID)
			if uuid == "" {
				uuid = strings.TrimSpace(cred.Username)
			}
			pass := strings.TrimSpace(cred.Password)
			if uuid == "" || pass == "" {
				continue
			}
			suffix := ""
			if len(credentials) > 1 {
				suffix = fmt.Sprintf("%d", i+1)
			}
			p := makeProxy(suffix)
			p["uuid"] = uuid
			p["password"] = pass
			copyTUICOpts(p)
			result = append(result, p)
			emitted++
		}
		if emitted == 0 {
			return nil, fmt.Errorf("listener %q: tuic-v5 requires users uuid→password (config or bound panel user)", l.Name)
		}

	case "shadowquic":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for ShadowQUIC client export", l.Name)
		}
		for i, cred := range credentials {
			// Only disambiguate when several users share the listener (P2-1).
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["username"] = cred.Username
			p["password"] = cred.Password
			for _, key := range []string{
				"sni", "alpn", "quic-versions", "zero-rtt", "udp-over-stream",
				"keep-alive-interval", "congestion-controller", "up", "down", "cwnd",
				"bbr-profile", "max-datagram-frame-size", "max-open-streams",
				"recv-window-conn", "recv-window", "disable-mtu-discovery",
			} {
				copyOption(p, opts, key)
			}
			if p["sni"] == nil {
				if ju, ok := opts["jls-upstream"].(map[string]interface{}); ok {
					if sni, ok := ju["sni"].(string); ok && strings.TrimSpace(sni) != "" {
						p["sni"] = sni
					} else if addr, ok := ju["addr"].(string); ok && strings.TrimSpace(addr) != "" {
						host := addr
						if h, _, err := net.SplitHostPort(addr); err == nil {
							host = h
						}
						p["sni"] = host
					}
				}
				// Final fallback: use server host as SNI.
				if p["sni"] == nil {
					p["sni"] = server
				}
			}
			if p["udp"] == nil {
				p["udp"] = true
			}
			if p["alpn"] == nil {
				p["alpn"] = []string{"h3"}
			}
			// quic-versions / congestion-controller / zero-rtt are NOT defaulted
			// here: the official docs (proxies/shadowquic.md) specify defaults of
			// v1 / cubic / false, which mihomo applies automatically when these
			// fields are absent. Inventing conflicting defaults (v2/bbr/true)
			// would override the listener's intent and break connectivity with
			// servers that don't support them. They pass through via copyOption
			// above only when present in the listener config.
			result = append(result, p)
		}
	case "anytls":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for AnyTLS client export", l.Name)
		}
		for i, cred := range credentials {
			// Only disambiguate when several users share the listener; a lone
			// user keeps the plain panel name so YAML / URI / sing-box exports
			// all show the same node name (P2-1).
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["password"] = cred.Password
			for _, key := range []string{
				"client-fingerprint", "udp", "idle-session-check-interval",
				"idle-session-timeout", "min-idle-session", "sni", "alpn",
				"skip-cert-verify", "name-cert-verify",
			} {
				copyOption(p, opts, key)
			}
			applyClientWrappers(p, opts, cred.Username)
			result = append(result, p)
		}
	case "mieru":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for Mieru client export", l.Name)
		}
		for i, cred := range credentials {
			// Only disambiguate when several users share the listener (P2-1).
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["username"] = cred.Username
			p["password"] = cred.Password
			for _, key := range []string{"transport", "multiplexing", "handshake-mode", "traffic-pattern"} {
				copyOption(p, opts, key)
			}
			result = append(result, p)
		}
	case "sudoku":
		uname := ""
		if len(credentials) > 0 {
			uname = credentials[0].Username
		}
		extras, err := protocolutil.SudokuClientProxyExtras(opts, uname)
		if err != nil {
			return nil, err
		}
		for i, extra := range extras {
			suffix := ""
			if len(extras) > 1 {
				suffix = fmt.Sprintf("%d", i+1)
			}
			p := makeProxy(suffix)
			p["udp"] = true
			for k, v := range extra {
				p[k] = v
			}
			result = append(result, p)
		}
	case "trusttunnel":
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for TrustTunnel client export", l.Name)
		}
		for i, cred := range credentials {
			// Only disambiguate when several users share the listener (P2-1).
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["username"] = cred.Username
			p["password"] = cred.Password
			for _, key := range []string{
				"client-fingerprint", "health-check", "udp", "sni", "alpn",
				"skip-cert-verify", "name-cert-verify", "quic", "congestion-controller",
				"bbr-profile", "max-connections", "min-streams", "max-streams",
			} {
				copyOption(p, opts, key)
			}
			result = append(result, p)
		}
	case "tsubasa":
		// Tsubasa v2 Streams: https://kazeyukiro.github.io/MetaDocs-preview/config/proxies/tsubasa/
		// Only fields present in both the listener and outbound schemas are carried.
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for Tsubasa client export", l.Name)
		}
		for _, key := range []string{
			"window", "policy", "conn-window", "stream-window", "stream-send-buffer",
			"max-rate", "tail-repair", "reorder", "reorder-hold", "reorder-depth",
			"fec-gen", "fec-min", "fec-max", "fec-flush", "fec-adapt", "fec-target",
			"mtu", "fec", "harq", "cc",
		} {
			copyOption(base, opts, key)
		}
		// Upstream requires `obfs: true` whenever the client sets obfs-prefix.
		// A listener obfs-prefix other than none means responses are obfuscated,
		// so the exported outbound enables obfs with the same prefix.
		if prefix, _ := opts["obfs-prefix"].(string); prefix != "" && prefix != "none" {
			base["obfs"] = true
			base["obfs-prefix"] = prefix
		}
		for i, cred := range credentials {
			password := strings.TrimSpace(cred.Password)
			if password == "" {
				continue
			}
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["password"] = password
			p["udp"] = true
			result = append(result, p)
		}
	case "naive":
		// Naive: https://kazeyukiro.github.io/MetaDocs-preview/config/proxies/naive/
		// Client fields emitted here are limited to the documented set.
		if len(credentials) == 0 {
			return nil, fmt.Errorf("listener %q requires at least one active user for Naive client export", l.Name)
		}
		_, naiveHasUDP, naiveHasTCP := naiveNetworksFromOpts(opts)
		certRaw, _ := opts["certificate"].(string)
		naiveCertPEM := export.MaterializeCertPEM(certRaw, l.ID)
		naiveHasTLS := strings.Contains(naiveCertPEM, "BEGIN CERTIFICATE")
		naiveProto := ""
		switch {
		case naiveHasUDP && !naiveHasTCP:
			naiveProto = "quic"
		case !naiveHasTLS:
			naiveProto = "http"
		}
		naiveSNI := export.BuildProfileFromConfig(l, server, opts).SNI
		if naiveHasTLS {
			// Naive uses Chromium's net stack, which always verifies the
			// certificate hostname against `sni` (it has no skip-cert-verify
			// option). BuildProfileFromConfig falls back to the bare connect IP
			// when the cert identity is "localhost" or an SNI was not pinned;
			// pair that IP `sni` with the certificate's own SAN identity so a
			// `ca`-pinned self-signed certificate actually matches its SAN.
			if net.ParseIP(naiveSNI) != nil || strings.TrimSpace(naiveSNI) == "" {
				if certSNI := certutil.PreferredSNIFromCert(naiveCertPEM); certSNI != "" {
					naiveSNI = certSNI
				}
			}
		}
		naiveSelfSigned := naiveHasTLS && certutil.InspectChainPEM([]byte(naiveCertPEM)).SelfSigned
		for i, cred := range credentials {
			username := strings.TrimSpace(cred.Username)
			password := strings.TrimSpace(cred.Password)
			if username == "" || password == "" {
				continue
			}
			suffix := ""
			if len(credentials) > 1 {
				suffix = credentialSuffix(credentials, i)
				if suffix == "" {
					suffix = fmt.Sprintf("%d", i+1)
				}
			}
			p := makeProxy(suffix)
			p["username"] = username
			p["password"] = password
			// QUIC congestion control is part of the documented naive proxy
			// schema; carry it so client exports (notably sing-box's naive
			// outbound quic_congestion_control) can honour it.
			if cc, ok := opts["congestion-controller"].(string); ok && strings.TrimSpace(cc) != "" {
				p["congestion-controller"] = cc
			}
			if naiveProto != "" {
				p["protocol"] = naiveProto
			}
			if naiveSNI != "" && naiveProto != "http" {
				p["sni"] = naiveSNI
			}
			if naiveSelfSigned {
				p["ca"] = naiveCertPEM
			}
			result = append(result, p)
		}
	case "http":
		if len(credentials) == 0 {
			// No auth HTTP inbound still exports a proxy (optional username/password).
			p := makeProxy("")
			result = append(result, p)
			break
		}
		for i, cred := range credentials {
			suffix := ""
			if len(credentials) > 1 {
				suffix = fmt.Sprintf("%d", i+1)
			}
			p := makeProxy(suffix)
			if u := strings.TrimSpace(cred.Username); u != "" {
				p["username"] = u
			}
			if cred.Password != "" {
				p["password"] = cred.Password
			}
			result = append(result, p)
		}
	case "socks", "mixed":
		if len(credentials) == 0 {
			p := makeProxy("")
			if l.UDP {
				p["udp"] = true
			}
			result = append(result, p)
			break
		}
		for i, cred := range credentials {
			suffix := ""
			if len(credentials) > 1 {
				suffix = fmt.Sprintf("%d", i+1)
			}
			p := makeProxy(suffix)
			if u := strings.TrimSpace(cred.Username); u != "" {
				p["username"] = u
			}
			if cred.Password != "" {
				p["password"] = cred.Password
			}
			if l.UDP {
				p["udp"] = true
			}
			result = append(result, p)
		}
	}
	// Smart access fields for every exported proxy (all protocols).
	for _, p := range result {
		ensureClientAccessTLS(p, l, server, opts)
		applyClientSkipCertVerify(p, opts, server, l.ID)
		// Mihomo and every client reject a scalar alpn; the panel schema once
		// allowed one through (P1-4). Normalize whatever survived the branches.
		normalizeClientAlpn(p)
		if protocol == "naive" {
			// Naive proxy docs do not define these client fields; trust is
			// carried by the documented `ca` field for self-signed certs.
			delete(p, "servername")
			delete(p, "skip-cert-verify")
			delete(p, "client-fingerprint")
			delete(p, "alpn")
			delete(p, "tls")
		}
	}
	return result, nil
}

// splitALPNList turns the panel's CSV storage form ("h2,http/1.1") into the
// string list every client expects. Commas and semicolons are separators;
// whitespace alone is not, because protocol names never contain it.
func splitALPNList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// normalizeClientAlpn converts scalar alpn values into the string-list form
// clients expect. A stray empty scalar is dropped so the protocol defaults
// apply instead of an invalid empty list.
func normalizeClientAlpn(p map[string]interface{}) {
	v, ok := p["alpn"]
	if !ok || p == nil {
		return
	}
	switch val := v.(type) {
	case string:
		if list := splitALPNList(val); len(list) > 0 {
			p["alpn"] = list
		} else {
			delete(p, "alpn")
		}
	case []interface{}:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok {
				out = append(out, splitALPNList(s)...)
			}
		}
		if len(out) > 0 {
			p["alpn"] = out
		} else {
			delete(p, "alpn")
		}
	}
}

func applyClientWrappers(p map[string]interface{}, opts map[string]interface{}, username string) {
	if value := realityClientOptions(opts); value != nil {
		p["reality-opts"] = value
		if p["client-fingerprint"] == nil {
			p["client-fingerprint"] = "chrome"
		}
		if p["tls"] == nil {
			p["tls"] = true
		}
		if p["udp"] == nil {
			p["udp"] = true
		}
		if p["alpn"] == nil {
			p["alpn"] = []string{"h2", "http/1.1"}
		}
		if p["network"] == nil {
			p["network"] = "tcp"
		}
	}
	if value := shadowTLSClientOptions(opts, username); value != nil {
		p["shadow-tls-opts"] = value
	}
	if value := resTLSClientOptions(opts); value != nil {
		p["restls-opts"] = value
	}
	if value := jlsClientOptions(opts); value != nil {
		p["jls-opts"] = value
	}
	// tlsmirror-opts: forward the listener-side `tlsmirror-config` block
	// verbatim to the client-side `tlsmirror-opts` shape per proxies-tls
	// wiki block 0. The listener and client structures are identical
	// (primary-key + explicit-nonce-ciphersuites + transport-layer-padding
	// + connection-enrolment + sequence-watermarking-enabled +
	// embedded-traffic-generator). Wiki note: VMess is currently the only
	// protocol that supports tlsmirror on the client side; the converter
	// still forwards the block for VMess/VLESS/Trojan uniformly so a
	// listener that later migrates its transport does not silently lose
	// the operator-supplied tlsmirror config. Matches panel path's
	// decodeTLSMirrorOpts helper (mui/bridge.go).
	if value := tlsmirrorClientOptions(opts); value != nil {
		p["tlsmirror-opts"] = value
	}
}

// applySSPluginWrappers translates the SS listener wrapper blocks
// (shadow-tls/res-tls/jls-config) into the SS `plugin` format documented in
// proxies/ss.md. Unlike VMess/VLESS/Trojan which use `shadow-tls-opts` /
// `restls-opts` / `jls-opts`, SS carries TLS-like wrappers as a plugin:
//
//	plugin: shadow-tls
//	plugin-opts:
//	  host: example.com
//	  password: xxx
//	  version: 3
//	client-fingerprint: chrome
//
// Only the first matching enabled wrapper is emitted (they are mutually
// exclusive on a single SS listener).
func applySSPluginWrappers(p map[string]interface{}, src map[string]interface{}, username string) {
	// kcptun (kcp-tun) is a UDP-over-TCP plugin documented on proxies-ss
	// wiki block 6. It is mutually exclusive with the TLS-like wrappers
	// below (the SS listener schema whitelists `kcp-tun` alongside
	// `shadow-tls` / `res-tls` / `jls-config`, but only one `plugin` value
	// is meaningful per SS outbound). Precedence matches the panel SS
	// module: kcptun is preferred over the TLS wrappers when both happen
	// to be enabled.
	if kcp, ok := src["kcp-tun"].(map[string]interface{}); ok {
		if enable, _ := kcp["enable"].(bool); enable {
			p["plugin"] = "kcptun"
			opts := map[string]interface{}{}
			// Plugin-opts field names mirror the listener kcp-tun keys
			// verbatim — proxies-ss wiki block 6 documents the exact
			// same names (key/crypt/mode/conn/autoexpire/...).
			for _, key := range []string{
				"key", "crypt", "mode", "conn", "autoexpire", "scavengettl",
				"ratelimit", "mtu", "sndwnd", "rcvwnd", "datashard", "parityshard",
				"dscp", "nocomp", "acknodelay", "nodelay", "interval", "resend",
				"sockbuf", "smuxver", "smuxbuf", "framesize", "streambuf", "keepalive",
			} {
				if v, ok := kcp[key]; ok {
					opts[key] = v
				}
			}
			p["plugin-opts"] = opts
			return
		}
	}
	if stls, ok := src["shadow-tls"].(map[string]interface{}); ok {
		if enable, _ := stls["enable"].(bool); enable {
			p["plugin"] = "shadow-tls"
			opts := map[string]interface{}{}
			version := protocolutil.ShadowTLSVersion(stls["version"])
			opts["version"] = version
			// v3 authenticates per user; v1/v2 use the listener-wide secret.
			listenerPassword, _ := stls["password"].(string)
			if pwd := protocolutil.ShadowTLSClientSecret(version, listenerPassword, protocolutil.ShadowTLSUserList(src), username); pwd != "" {
				opts["password"] = pwd
			}
			if host := protocolutil.ShadowTLSHost(src); host != "" {
				opts["host"] = host
			}
			p["plugin-opts"] = opts
			p["client-fingerprint"] = ssClientFingerprint(src)
			return
		}
	}
	if restls, ok := src["res-tls"].(map[string]interface{}); ok {
		if enable, _ := restls["enable"].(bool); enable {
			p["plugin"] = "restls"
			opts := map[string]interface{}{}
			if dest, ok := restls["dest"].(string); ok {
				opts["host"] = stripHostPort(dest)
			}
			if pwd, ok := restls["password"].(string); ok {
				opts["password"] = pwd
			}
			// version-hint is not in the listener config; default to tls13
			// (matches the panel SS module and the restls proxy doc example).
			opts["version-hint"] = "tls13"
			if script, ok := restls["restls-script"].(string); ok && script != "" {
				opts["restls-script"] = script
			}
			p["plugin-opts"] = opts
			p["client-fingerprint"] = ssClientFingerprint(src)
			return
		}
	}
	if jls, ok := src["jls-config"].(map[string]interface{}); ok {
		if enable, _ := jls["enable"].(bool); enable {
			p["plugin"] = "jls"
			opts := map[string]interface{}{}
			if dest, ok := jls["dest"].(string); ok {
				opts["host"] = stripHostPort(dest)
			}
			// JLS users: use first user's username+password (single-user case).
			if users, ok := jls["users"].([]interface{}); ok && len(users) > 0 {
				if u, ok := users[0].(map[string]interface{}); ok {
					if un, ok := u["username"].(string); ok {
						opts["username"] = un
					}
					if pwd, ok := u["password"].(string); ok {
						opts["password"] = pwd
					}
				}
			}
			if alpn, ok := jls["alpn"]; ok {
				opts["alpn"] = alpn
			}
			p["plugin-opts"] = opts
			p["client-fingerprint"] = ssClientFingerprint(src)
			return
		}
	}
}

// ssClientFingerprint returns the listener's client-fingerprint if set,
// otherwise defaults to "chrome" (the documented default for SS plugins).
func ssClientFingerprint(src map[string]interface{}) string {
	if cf, ok := src["client-fingerprint"].(string); ok && strings.TrimSpace(cf) != "" {
		return strings.TrimSpace(cf)
	}
	return "chrome"
}

// applySnellObfsOpts translates a Snell listener's TLS-like wrapper blocks
// (shadow-tls/res-tls/jls-config) into the snell `obfs-opts` format documented
// in proxies/snell.md. Snell carries these wrappers as obfs-opts (with a
// `mode` field) rather than the `plugin`/`plugin-opts` form used by SS.
//
// Only the first matching enabled wrapper is emitted (they are mutually
// exclusive on a single Snell listener). When the listener config already
// provides an explicit `obfs-opts` block it is left untouched.
func applySnellObfsOpts(p map[string]interface{}, src map[string]interface{}, username string) {
	if _, ok := p["obfs-opts"]; ok {
		return
	}
	if stls, ok := src["shadow-tls"].(map[string]interface{}); ok {
		if enable, _ := stls["enable"].(bool); enable {
			opts := map[string]interface{}{"mode": "shadow-tls"}
			// v3 authenticates per user; v1/v2 use the listener-wide secret.
			version := protocolutil.ShadowTLSVersion(stls["version"])
			opts["version"] = version
			listenerPassword, _ := stls["password"].(string)
			if pwd := protocolutil.ShadowTLSClientSecret(version, listenerPassword, protocolutil.ShadowTLSUserList(src), username); pwd != "" {
				opts["password"] = pwd
			}
			if alpn, ok := stls["alpn"]; ok {
				opts["alpn"] = alpn
			}
			// host from handshake.dest (strip :port).
			if hs, ok := stls["handshake"].(map[string]interface{}); ok {
				if dest, ok := hs["dest"].(string); ok {
					opts["host"] = stripHostPort(dest)
				}
			}
			p["obfs-opts"] = opts
			return
		}
	}
	if restls, ok := src["res-tls"].(map[string]interface{}); ok {
		if enable, _ := restls["enable"].(bool); enable {
			opts := map[string]interface{}{
				"mode":         "restls",
				"version-hint": "tls13",
			}
			if dest, ok := restls["dest"].(string); ok {
				opts["host"] = stripHostPort(dest)
			}
			if pwd, ok := restls["password"].(string); ok {
				opts["password"] = pwd
			}
			if script, ok := restls["restls-script"].(string); ok && script != "" {
				opts["restls-script"] = script
			}
			p["obfs-opts"] = opts
			return
		}
	}
	if jls, ok := src["jls-config"].(map[string]interface{}); ok {
		if enable, _ := jls["enable"].(bool); enable {
			opts := map[string]interface{}{"mode": "jls"}
			if dest, ok := jls["dest"].(string); ok {
				opts["host"] = stripHostPort(dest)
			}
			// JLS users: use first user's username+password (single-user case).
			if users, ok := jls["users"].([]interface{}); ok && len(users) > 0 {
				if u, ok := users[0].(map[string]interface{}); ok {
					if un, ok := u["username"].(string); ok {
						opts["username"] = un
					}
					if pwd, ok := u["password"].(string); ok {
						opts["password"] = pwd
					}
				}
			}
			p["obfs-opts"] = opts
			return
		}
	}
}

// stripHostPort removes the :port suffix from a host:port string, returning
// the bare hostname. If the input has no port, it is returned unchanged.
func stripHostPort(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

func decodeOptions(raw string) (map[string]interface{}, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]interface{}{}, nil
	}
	var options map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &options); err != nil {
		return nil, err
	}
	if options == nil {
		options = map[string]interface{}{}
	}
	return options, nil
}

// normalizeTUICToken converts listener token ([]string) to client string.
func normalizeTUICToken(token interface{}) interface{} {
	// Listener stores token as []string; proxies-tuic client uses a single string.
	switch v := token.(type) {
	case string:
		return v
	case []string:
		if len(v) > 0 {
			return v[0]
		}
		return ""
	case []interface{}:
		if len(v) > 0 {
			return fmt.Sprint(v[0])
		}
		return ""
	default:
		return token
	}
}

// applyClientSkipCertVerify sets skip-cert-verify on a client proxy map using
// smart cert detection (panel self-signed, host match, explicit override).

// ensureClientAccessTLS fills TLS hostname / fingerprint for CDN and domain
// access profiles. Listener config often omits sni (panel-only / stripped),
// while clients still need servername when connecting via Cloudflare or a
// public domain on 443.

// applyMuxOptionAsSmux maps listener mux-option to client smux.
// Empty mux-option objects are ignored so we do not force enabled:true.
func applyMuxOptionAsSmux(p, opts map[string]interface{}) {
	if p == nil || opts == nil {
		return
	}
	mux, ok := opts["mux-option"].(map[string]interface{})
	if !ok || len(mux) == 0 {
		return
	}
	smux := map[string]interface{}{}
	if v, ok := mux["padding"]; ok {
		smux["padding"] = v
	}
	if brutal, ok := mux["brutal"].(map[string]interface{}); ok && len(brutal) > 0 {
		smux["brutal-opts"] = brutal
	}
	// Only emit when there is real content.
	if len(smux) == 0 {
		return
	}
	smux["enabled"] = true
	p["smux"] = smux
}

// ensureVMessClientRequiredFields fills Mihomo-required client fields for type: vmess.
// Wiki (proxies/vmess): alterId and cipher are required; missing values make Clash/Mihomo
// reject the whole subscription with "has unset fields: alterId, cipher".
func ensureVMessClientRequiredFields(protocol string, p map[string]interface{}) {
	if protocol != "vmess" || p == nil {
		return
	}
	if _, ok := p["alterId"]; !ok || p["alterId"] == nil {
		p["alterId"] = 0
	}
	cipher, _ := p["cipher"].(string)
	if strings.TrimSpace(cipher) == "" {
		p["cipher"] = "auto"
	}
}

func ensureClientAccessTLS(p map[string]interface{}, l models.Listener, server string, opts map[string]interface{}) {
	if p == nil {
		return
	}
	accessSNI := strings.TrimSpace(l.AccessSNI)
	publicHost := netutil.NormalizeHost(l.PublicHost)
	publicPort := strings.TrimSpace(l.PublicPort)
	if publicPort == "" {
		publicPort = strings.TrimSpace(l.Port)
	}
	network, _ := p["network"].(string)
	network = strings.ToLower(strings.TrimSpace(network))
	typ, _ := p["type"].(string)
	typ = strings.ToLower(strings.TrimSpace(typ))

	cfg := map[string]interface{}{}
	if opts != nil {
		for k, v := range opts {
			cfg[k] = v
		}
	}
	if s, ok := p["sni"].(string); ok && strings.TrimSpace(s) != "" {
		cfg["sni"] = strings.TrimSpace(s)
	} else if s, ok := p["servername"].(string); ok && strings.TrimSpace(s) != "" {
		cfg["sni"] = strings.TrimSpace(s)
	}
	if certPEMFromOpts(opts) != "" {
		cfg["certificate"] = certPEMFromOpts(opts)
	}
	profile := export.BuildProfileFromConfig(l, server, cfg)
	resolved := profile.SNI
	hint := resolved
	if hint == "" {
		hint = accessSNI
	}
	if hint == "" {
		hint = publicHost
	}
	if hint == "" {
		hint = strings.TrimSpace(server)
	}
	hint = strings.Trim(hint, "[]")
	domainHint := hint != "" && net.ParseIP(hint) == nil
	cdnPort := publicPort == "443" || publicPort == "8443" || publicPort == "2053" || publicPort == "2083" || publicPort == "2087" || publicPort == "2096"

	// Edge CDN: classic stream proxies over WS/gRPC/HTTP need client-side TLS
	// even when the origin listener is allow-insecure (no certificate).
	if domainHint && cdnPort {
		switch network {
		case "ws", "grpc", "http", "h2", "xhttp":
			switch typ {
			case "vless", "vmess", "trojan":
				p["tls"] = true
			}
		}
	}

	// Protocols that always speak TLS/QUIC toward the published endpoint.
	tlsNative := typ == "hysteria2" || typ == "tuic" || typ == "anytls" || typ == "shadowquic" || typ == "trusttunnel"
	tlsOn := tlsNative
	switch v := p["tls"].(type) {
	case bool:
		tlsOn = tlsOn || v
	case string:
		tlsOn = tlsOn || strings.EqualFold(v, "true")
	}
	if _, ok := p["reality-opts"]; ok {
		tlsOn = true
	}
	if !tlsOn {
		return
	}

	// Reality keeps servername from reality-config.server-names — do not overwrite.
	// TLS wrappers (shadow-tls / res-tls / jls) likewise own the TLS identity:
	// their handshake target, not the listener certificate, is the valid SNI.
	_, isReality := p["reality-opts"]
	wrapperSNI := wrapperServerName(opts)
	if !isReality && wrapperSNI == "" {
		if resolved != "" {
			p["sni"] = resolved
			p["servername"] = resolved
		} else if p["servername"] == nil && p["sni"] == nil && hint != "" {
			p["servername"] = hint
			p["sni"] = hint
		} else if p["servername"] == nil {
			if s, ok := p["sni"].(string); ok && strings.TrimSpace(s) != "" {
				p["servername"] = strings.TrimSpace(s)
			} else if hint != "" {
				p["servername"] = hint
				p["sni"] = hint
			}
		} else if p["sni"] == nil {
			if s, ok := p["servername"].(string); ok && strings.TrimSpace(s) != "" {
				p["sni"] = strings.TrimSpace(s)
			}
		}
	}
	if wrapperSNI != "" {
		// The wrapper's masquerade host is authoritative even if copyClientTLS
		// already derived a different identity from the listener certificate.
		p["sni"] = wrapperSNI
		p["servername"] = wrapperSNI
	}

	switch typ {
	case "vless", "vmess", "trojan", "anytls", "trusttunnel":
		if p["client-fingerprint"] == nil {
			if fp := strings.TrimSpace(l.ClientFingerprint); fp != "" {
				p["client-fingerprint"] = fp
			} else if fp, ok := p["fingerprint"].(string); ok && strings.TrimSpace(fp) != "" {
				p["client-fingerprint"] = strings.TrimSpace(fp)
			} else {
				p["client-fingerprint"] = "chrome"
			}
		}
	}

	if network == "ws" {
		ws, _ := p["ws-opts"].(map[string]interface{})
		if ws == nil {
			ws = map[string]interface{}{"path": "/"}
			p["ws-opts"] = ws
		}
		headers, _ := ws["headers"].(map[string]interface{})
		if headers == nil {
			headers = map[string]interface{}{}
		}
		// The dial address (p["server"]) is never a valid Host identity: it may
		// be a bare IP while the edge routes on the SNI hostname. copyTransport
		// leaves headers empty in that case, and the resolved hint fills it here
		// once BuildProfile has consulted the certificate / access_sni.
		if h, _ := headers["Host"].(string); domainHint && (strings.TrimSpace(h) == "" || net.ParseIP(strings.Trim(h, "[]")) != nil) {
			if wrapperSNI != "" {
				headers["Host"] = wrapperSNI
			} else {
				headers["Host"] = hint
			}
			ws["headers"] = headers
		}
	}

	// ALPN: listener.access_alpn is the client-facing override and must reach
	// every plain-TLS client (YAML, sing-box). Reality keeps its own pairing
	// from reality-config; a TLS wrapper keeps the masquerade site's pairing.
	if _, isReality := p["reality-opts"]; !isReality && wrapperSNI == "" {
		if list := splitALPNList(l.AccessALPN); len(list) > 0 {
			p["alpn"] = list
		}
	}
}

func applyClientSkipCertVerify(p, opts map[string]interface{}, connectHost string, listenerID uint) {
	if p == nil {
		return
	}
	if _, isReality := p["reality-opts"]; isReality {
		p["skip-cert-verify"] = true
		return
	}
	cfg := map[string]interface{}{}
	if opts != nil {
		for k, v := range opts {
			cfg[k] = v
		}
	}
	for _, key := range []string{"sni", "servername"} {
		if v, ok := p[key].(string); ok && strings.TrimSpace(v) != "" {
			cfg["sni"] = strings.TrimSpace(v)
			break
		}
	}
	l := models.Listener{BaseModel: models.BaseModel{ID: listenerID}}
	profile := export.BuildProfileFromConfig(l, connectHost, cfg)
	if profile.SkipCert {
		p["skip-cert-verify"] = true
	} else {
		delete(p, "skip-cert-verify")
	}
}

func certPEMFromOpts(opts map[string]interface{}) string {
	if opts == nil {
		return ""
	}
	switch v := opts["certificate"].(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return ""
	}
}

func copyClientTLS(dst, src map[string]interface{}) {
	if _, ok := src["certificate"]; ok {
		dst["tls"] = true
	}
	if _, ok := src["reality-config"]; ok {
		dst["tls"] = true
	}
	if enabledWrapper(src, "shadow-tls") || enabledWrapper(src, "res-tls") || enabledWrapper(src, "jls-config") {
		dst["tls"] = true
	}
	for _, key := range []string{"sni", "servername", "alpn", "fingerprint", "client-fingerprint", "skip-cert-verify", "name-cert-verify"} {
		copyOption(dst, src, key)
	}
	// Smart skip: panel self-signed / explicit; formal matching host left to caller
	// (copyClientTLS has no connect host — use ShouldSkipCertVerify for panel PEM).
	if certutil.ShouldSkipCertVerify(src) {
		dst["skip-cert-verify"] = true
	}
	if dst["sni"] == nil && dst["servername"] == nil {
		if reality, ok := src["reality-config"].(map[string]interface{}); ok {
			if sni, ok := firstStringValue(reality["server-names"]); ok {
				dst["servername"] = sni
			}
		}
		if dst["servername"] == nil {
			// ShadowTLS / Restls / JLS terminate TLS at the masquerade host;
			// the listener's own certificate never participates in the client
			// handshake, so the wrapper's target is the only valid SNI.
			if sni := wrapperServerName(src); sni != "" {
				dst["servername"] = sni
				dst["sni"] = sni
			}
		}
	}
	if dst["servername"] == nil {
		if sni, ok := dst["sni"].(string); ok && sni != "" {
			dst["servername"] = sni
		}
	}
	// Ensure sni is set when only servername was derived (e.g. from
	// reality-config.server-names). Trojan and other protocols use "sni"
	// as the client-side TLS hostname, not "servername".
	if dst["sni"] == nil {
		if sn, ok := dst["servername"].(string); ok && sn != "" {
			dst["sni"] = sn
		}
	}
	// ech-opts is a documented client-side TLS field (proxies-tls wiki
	// block 0) with no direct listener-side counterpart (the listener
	// carries `ech-key` only — deriving the ECH config list from a raw key
	// is non-trivial and out of scope here). When the operator sets an
	// `ech-opts` block in the listener Config JSON via the panel's
	// free-form JSON editor, forward it verbatim to the client YAML.
	if v, ok := src["ech-opts"]; ok {
		dst["ech-opts"] = v
	}
}

// wrapperServerName returns the TLS identity imposed by an enabled TLS wrapper
// (ShadowTLS / Restls / JLS). These wrappers terminate TLS at the masquerade
// host, so a client must send that host as SNI — the listener's certificate or
// access_sni is irrelevant and produces a handshake failure. jls-config already
// followed this rule; shadow-tls and res-tls were silently ignored, which made
// every exported wrapper node dial the wrong SNI.
func wrapperServerName(src map[string]interface{}) string {
	if stls, ok := src["shadow-tls"].(map[string]interface{}); ok && enabledWrapper(src, "shadow-tls") {
		if hs, ok := stls["handshake"].(map[string]interface{}); ok {
			if dest, ok := hs["dest"].(string); ok && strings.TrimSpace(dest) != "" {
				return stripHostPort(dest)
			}
		}
	}
	if restls, ok := src["res-tls"].(map[string]interface{}); ok && enabledWrapper(src, "res-tls") {
		if dest, ok := restls["dest"].(string); ok && strings.TrimSpace(dest) != "" {
			return stripHostPort(dest)
		}
	}
	if jls, ok := src["jls-config"].(map[string]interface{}); ok && enabledWrapper(src, "jls-config") {
		if sni, ok := jls["sni"].(string); ok && strings.TrimSpace(sni) != "" {
			return strings.TrimSpace(sni)
		}
		if dest, ok := jls["dest"].(string); ok && strings.TrimSpace(dest) != "" {
			return stripHostPort(dest)
		}
	}
	return ""
}

func enabledWrapper(src map[string]interface{}, key string) bool {
	raw, ok := src[key]
	if !ok || raw == nil {
		return false
	}
	if m, ok := raw.(map[string]interface{}); ok {
		if en, ok := m["enable"].(bool); ok {
			return en
		}
		return len(m) > 0
	}
	return false
}

func copyTransport(dst, src map[string]interface{}) {
	if path, ok := src["ws-path"].(string); ok && strings.TrimSpace(path) != "" {
		dst["network"] = "ws"
		wsOpts := map[string]interface{}{"path": path}
		headers := map[string]interface{}{}
		if raw, ok := src["ws-headers"].(map[string]interface{}); ok {
			for k, v := range raw {
				headers[k] = v
			}
		}
		// CDN-fronted WS clients need a Host header. If the listener left
		// ws-headers empty, reuse TLS SNI / servername from the proxy. The dial
		// address (server) is deliberately NOT a candidate: it is frequently a
		// raw IP while the edge routes on the hostname, so ensureClientAccessTLS
		// fills the field later from the resolved access identity.
		if hostStr, _ := headers["Host"].(string); strings.TrimSpace(hostStr) == "" {
			for _, key := range []string{"sni", "servername"} {
				if v, ok := dst[key].(string); ok && strings.TrimSpace(v) != "" {
					headers["Host"] = strings.TrimSpace(v)
					break
				}
			}
			// Last resort: the certificate's best identity. The URI exporters
			// derive the WS Host the same way, so this keeps the YAML and the
			// share links in agreement instead of emitting the raw server IP
			// (P2-3). "localhost" is never useful for a client dialling the
			// published endpoint (P2-4).
			if h, _ := headers["Host"].(string); strings.TrimSpace(h) == "" || net.ParseIP(h) != nil {
				if pem := certPEMFromOpts(src); pem != "" {
					if sni := certutil.PreferredSNIFromCert(pem); sni != "" &&
						net.ParseIP(sni) == nil && !strings.EqualFold(sni, "localhost") {
						headers["Host"] = sni
					}
				}
			}
		}
		if len(headers) > 0 {
			wsOpts["headers"] = headers
		}
		dst["ws-opts"] = wsOpts
	}
	if service, ok := src["grpc-service-name"].(string); ok && strings.TrimSpace(service) != "" {
		dst["network"] = "grpc"
		opts := map[string]interface{}{"grpc-service-name": service}
		// Optional grpc-opts fields documented on proxies-transport
		// wiki block 2 (grpc-user-agent / ping-interval /
		// max-connections / min-streams / max-streams). The listener
		// schema only whitelists `grpc-service-name`; the panel can
		// still set these via the listener Config JSON (the converter
		// forwards them verbatim when present).
		for _, key := range []string{"grpc-user-agent", "ping-interval", "max-connections", "min-streams", "max-streams"} {
			if v, ok := src[key]; ok {
				opts[key] = v
			}
		}
		dst["grpc-opts"] = opts
	}
	if value, ok := src["xhttp-config"]; ok && value != nil {
		dst["network"] = "xhttp"
		dst["xhttp-opts"] = value
	}
	// mkcp-config → mkcp-opts (VMess only per mihomo docs).
	// Listener and client field names are identical (minus `enable`).
	if mkcp, ok := src["mkcp-config"].(map[string]interface{}); ok {
		if enable, _ := mkcp["enable"].(bool); enable {
			dst["network"] = "mkcp"
			opts := map[string]interface{}{}
			for _, key := range []string{"mtu", "tti", "uplink-capacity", "downlink-capacity", "congestion", "write-buffer", "read-buffer", "seed", "header"} {
				if v, ok := mkcp[key]; ok {
					opts[key] = v
				}
			}
			dst["mkcp-opts"] = opts
		}
	}
	// mekya-config → mekya-opts (VMess only per mihomo docs).
	// The listener mekya-config field names differ from the client mekya-opts
	// field names. The kcp sub-block maps 1:1. The URL field has no listener
	// counterpart and is left empty (operator must set it manually).
	//
	// `polling-interval-initial` and `h2-pool-size` (client-only fields per
	// proxies-transport mekya-opts wiki) are passed through verbatim when
	// present in the listener's mekya-config block. NOTE: the VMess listener
	// schema in internal/mihomo/config/listener_schema_registry.go does NOT
	// currently whitelist these two paths in its NestedFields list, so the
	// panel cannot set them until Task A / a follow-up adds them. They are
	// handled here so future schema additions work transparently.
	if mekya, ok := src["mekya-config"].(map[string]interface{}); ok {
		if enable, _ := mekya["enable"].(bool); enable {
			dst["network"] = "mekya"
			opts := map[string]interface{}{}
			if v, ok := mekya["max-write-size"]; ok {
				opts["max-request-size"] = v
			}
			if v, ok := mekya["max-write-duration-ms"]; ok {
				opts["max-write-delay"] = v
			}
			// `polling-interval-initial` (int, ms) and `h2-pool-size` (int)
			// are wiki-documented client mekya-opts fields with no listener
			// counterpart in inbound-vmess. Forward as-is when supplied.
			if v, ok := mekya["polling-interval-initial"]; ok {
				opts["polling-interval-initial"] = v
			}
			if v, ok := mekya["h2-pool-size"]; ok {
				opts["h2-pool-size"] = v
			}
			if v, ok := mekya["url"]; ok {
				opts["url"] = v
			}
			if v, ok := mekya["max-request-size"]; ok {
				opts["max-request-size"] = v
			}
			if v, ok := mekya["max-write-delay"]; ok {
				opts["max-write-delay"] = v
			}
			if kcp, ok := mekya["kcp"].(map[string]interface{}); ok {
				kcpOpts := map[string]interface{}{}
				for _, key := range []string{"mtu", "tti", "uplink-capacity", "downlink-capacity", "congestion", "write-buffer", "read-buffer", "seed", "header"} {
					if v, ok := kcp[key]; ok {
						kcpOpts[key] = v
					}
				}
				opts["kcp"] = kcpOpts
			}
			dst["mekya-opts"] = opts
		}
	}
	// VLESS flow (XTLS Vision) is TCP-only. The transport has just been resolved
	// into `network`, so drop a flow that no longer applies: a listener switched
	// to ws/grpc/xhttp still carries the old value, and a client given it refuses
	// to connect.
	if network, _ := dst["network"].(string); network != "" {
		switch strings.ToLower(strings.TrimSpace(network)) {
		case "tcp", "raw":
			// keep
		default:
			delete(dst, "flow")
		}
	}
}

func realityClientOptions(src map[string]interface{}) map[string]interface{} {
	cfg, ok := src["reality-config"].(map[string]interface{})
	if !ok {
		return nil
	}
	publicKey, err := deriveRealityPublicKey(cfg)
	if err != nil || publicKey == "" {
		return nil
	}
	result := map[string]interface{}{"public-key": publicKey}
	if ids, ok := cfg["short-id"].([]interface{}); ok && len(ids) > 0 {
		result["short-id"] = ids[0]
	} else if value, ok := cfg["short-id"]; ok {
		result["short-id"] = value
	}
	if v, ok := cfg["support-x25519mlkem768"]; ok {
		result["support-x25519mlkem768"] = v
	}
	return result
}

func deriveRealityPublicKey(cfg map[string]interface{}) (string, error) {
	if public, ok := cfg["public-key"].(string); ok && strings.TrimSpace(public) != "" {
		return strings.TrimSpace(public), nil
	}
	private, ok := cfg["private-key"].(string)
	if !ok || strings.TrimSpace(private) == "" {
		return "", fmt.Errorf("reality-config missing public-key and private-key")
	}
	var raw []byte
	var err error
	for _, decode := range []func(string) ([]byte, error){
		base64.RawStdEncoding.DecodeString, base64.StdEncoding.DecodeString,
		base64.RawURLEncoding.DecodeString, base64.URLEncoding.DecodeString,
	} {
		raw, err = decode(strings.TrimSpace(private))
		if err == nil && len(raw) == 32 {
			break
		}
		raw = nil
	}
	if len(raw) != 32 {
		return "", fmt.Errorf("invalid Reality private key")
	}
	public, err := curve25519.X25519(raw, curve25519.Basepoint)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(public), nil
}

func firstStringValue(v interface{}) (string, bool) {
	if s, ok := v.(string); ok {
		return s, s != ""
	}
	if a, ok := v.([]interface{}); ok && len(a) > 0 {
		s, _ := a[0].(string)
		return s, s != ""
	}
	if a, ok := v.([]string); ok && len(a) > 0 {
		return a[0], a[0] != ""
	}
	return "", false
}

func shadowTLSClientOptions(src map[string]interface{}, username string) map[string]interface{} {
	cfg, ok := src["shadow-tls"].(map[string]interface{})
	if !ok || !enabledWrapper(src, "shadow-tls") {
		return nil
	}
	version := protocolutil.ShadowTLSVersion(cfg["version"])
	listenerPassword, _ := cfg["password"].(string)
	password := protocolutil.ShadowTLSClientSecret(version, listenerPassword, protocolutil.ShadowTLSUserList(src), username)
	if password == "" {
		return nil
	}
	// v3 stores its secrets in users[]; copying only the listener password
	// produced a shadow-tls-opts block without a password, which mihomo
	// rejects at load time.
	return map[string]interface{}{"version": version, "password": password}
}

func firstCredentialName(credentials []user.Credential) string {
	if len(credentials) == 0 {
		return ""
	}
	return credentials[0].Username
}

func resTLSClientOptions(src map[string]interface{}) map[string]interface{} {
	cfg, ok := src["res-tls"].(map[string]interface{})
	if !ok {
		return nil
	}
	result := map[string]interface{}{}
	if value, ok := cfg["password"]; ok {
		result["password"] = value
	}
	if value, ok := cfg["version-hint"]; ok {
		result["version-hint"] = value
	}
	// restls-script is a documented client field (tls.md L190-192) used to
	// control the post-handshake Restls carrier traffic script.
	if script, ok := cfg["restls-script"].(string); ok && script != "" {
		result["restls-script"] = script
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// tlsmirrorClientOptions forwards the listener-side `tlsmirror-config` block
// to the client-side `tlsmirror-opts` shape per proxies-tls wiki block 0.
// The block is passed through verbatim since the listener and client
// structures are identical (primary-key + explicit-nonce-ciphersuites +
// transport-layer-padding + connection-enrolment + sequence-watermarking-
// enabled + embedded-traffic-generator). Returns nil when the listener has
// no tlsmirror-config (matches panel path's decodeTLSMirrorOpts helper in
// mui/bridge.go).
func tlsmirrorClientOptions(src map[string]interface{}) map[string]interface{} {
	cfg, ok := src["tlsmirror-config"].(map[string]interface{})
	if !ok || len(cfg) == 0 {
		return nil
	}
	// Client tlsmirror-opts (proxies/tls): no dest/proxy (inbound-only).
	result := map[string]interface{}{}
	for _, key := range []string{
		"primary-key",
		"explicit-nonce-ciphersuites",
		"defer-instance-derived-write-time",
		"transport-layer-padding",
		"connection-enrolment",
		"sequence-watermarking-enabled",
		"embedded-traffic-generator",
	} {
		if v, ok := cfg[key]; ok && v != nil {
			result[key] = v
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// jlsClientOptions exports JLS credentials for the client restls/jls-opts block.
//
// Known limitation (P3-2): only the first user in jls-config.users is exported.
// Although applyClientWrappers is invoked once per protocol credential, the
// credential identifier differs per protocol (UUID for vmess/vless, password
// for trojan/anytls) and cannot be matched reliably against jls-config.users
// which keys users by {username, password}. Per-user matching would require an
// explicit listener-side mapping table that the current schema does not carry.
// For the shared single-JLS-user deployment (the documented common case) this
// is correct; multi-JLS-user listeners currently fall back to the first user.
func jlsClientOptions(src map[string]interface{}) map[string]interface{} {
	cfg, ok := src["jls-config"].(map[string]interface{})
	if !ok {
		return nil
	}
	result := map[string]interface{}{}
	if users, ok := cfg["users"].([]interface{}); ok && len(users) > 0 {
		if first, ok := users[0].(map[string]interface{}); ok {
			if value, ok := first["username"]; ok {
				result["username"] = value
			}
			if value, ok := first["password"]; ok {
				result["password"] = value
			}
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func cloneMap(src map[string]interface{}) map[string]interface{} {
	dst := make(map[string]interface{}, len(src))
	for key, value := range src {
		dst[key] = value
	}
	return dst
}

func copyOption(dst, src map[string]interface{}, key string) {
	if value, ok := src[key]; ok {
		dst[key] = value
	}
}

func boolValue(v interface{}) bool {
	b, _ := v.(bool)
	return b
}

func clientSupportsUDP(protocol string) bool {
	switch protocol {
	case "shadowsocks", "snell", "vmess", "vless", "trojan",
		"hysteria2", "tuic", "tuic-v4", "tuic-v5", "shadowquic",
		"anytls", "trusttunnel", "socks", "tsubasa":
		return true
	default:
		return false
	}
}

func credentialSuffix(credentials []user.Credential, index int) string {
	if index >= 0 && index < len(credentials) && credentials[index].Username != "" {
		return credentials[index].Username
	}
	return ""
}

func userFieldFromOpts(opts map[string]interface{}, uuid, field string) interface{} {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return nil
	}
	list, ok := opts["users"].([]interface{})
	if !ok {
		return nil
	}
	for _, item := range list {
		row, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if strings.TrimSpace(fmt.Sprint(row["uuid"])) != uuid {
			continue
		}
		if value, exists := row[field]; exists && value != nil && fmt.Sprint(value) != "" {
			return value
		}
	}
	return nil
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// credentialsFromListenerConfig builds synthetic credentials from Mihomo-style
// listener config so subscription/share works without a panel user binding.
func credentialsFromListenerConfig(protocol string, opts map[string]interface{}) []user.Credential {
	var out []user.Credential
	switch protocol {
	case "shadowsocks", "snell", "sudoku":
		key := "password"
		if protocol == "snell" {
			key = "psk"
		}
		if protocol == "sudoku" {
			key = "key"
		}
		if v, ok := opts[key].(string); ok && strings.TrimSpace(v) != "" {
			out = append(out, user.Credential{Password: strings.TrimSpace(v)})
		}
	case "tuic-v4":
		if tok, ok := opts["token"]; ok {
			switch x := tok.(type) {
			case string:
				if strings.TrimSpace(x) != "" {
					out = append(out, user.Credential{Password: strings.TrimSpace(x)})
				}
			case []interface{}:
				for _, item := range x {
					if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
						out = append(out, user.Credential{Password: strings.TrimSpace(s)})
					}
				}
			case []string:
				for _, s := range x {
					if strings.TrimSpace(s) != "" {
						out = append(out, user.Credential{Password: strings.TrimSpace(s)})
					}
				}
			}
		}
	case "tuic-v5":
		if users, ok := opts["users"].(map[string]interface{}); ok {
			for uuid, pw := range users {
				if s, ok := pw.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, user.Credential{UUID: uuid, Username: uuid, Password: strings.TrimSpace(s)})
				}
			}
		}
	case "tuic":
		// Legacy: token-only → v4; else users map → v5
		if tuicTokenNonEmpty(opts["token"]) && !tuicConfigHasUsers(opts) {
			if tok, ok := opts["token"]; ok {
				switch x := tok.(type) {
				case string:
					if strings.TrimSpace(x) != "" {
						out = append(out, user.Credential{Password: strings.TrimSpace(x)})
					}
				case []interface{}:
					for _, item := range x {
						if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
							out = append(out, user.Credential{Password: strings.TrimSpace(s)})
						}
					}
				case []string:
					for _, s := range x {
						if strings.TrimSpace(s) != "" {
							out = append(out, user.Credential{Password: strings.TrimSpace(s)})
						}
					}
				}
			}
		} else if users, ok := opts["users"].(map[string]interface{}); ok {
			for uuid, pw := range users {
				if s, ok := pw.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, user.Credential{UUID: uuid, Username: uuid, Password: strings.TrimSpace(s)})
				}
			}
		}
	case "anytls", "hysteria2", "mieru", "trusttunnel", "shadowquic", "trojan", "naive", "tsubasa":
		if users, ok := opts["users"].(map[string]interface{}); ok {
			for name, pw := range users {
				if s, ok := pw.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, user.Credential{Username: name, Password: strings.TrimSpace(s)})
				}
			}
		}
		if arr, ok := opts["users"].([]interface{}); ok {
			for _, item := range arr {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				u, _ := m["username"].(string)
				pw, _ := m["password"].(string)
				uuid, _ := m["uuid"].(string)
				if strings.TrimSpace(pw) == "" && strings.TrimSpace(uuid) == "" {
					continue
				}
				out = append(out, user.Credential{Username: u, Password: pw, UUID: uuid})
			}
		}
		if protocol == "anytls" || protocol == "hysteria2" || protocol == "tsubasa" {
			if v, ok := opts["password"].(string); ok && strings.TrimSpace(v) != "" && len(out) == 0 {
				out = append(out, user.Credential{Password: strings.TrimSpace(v)})
			}
		}
	case "vless", "vmess":
		if arr, ok := opts["users"].([]interface{}); ok {
			for _, item := range arr {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				uuid, _ := m["uuid"].(string)
				if uuid == "" {
					uuid, _ = m["username"].(string)
				}
				if strings.TrimSpace(uuid) == "" {
					continue
				}
				pw, _ := m["password"].(string)
				out = append(out, user.Credential{UUID: uuid, Username: uuid, Password: pw})
			}
		}
	}
	return out
}

func tuicTokenNonEmpty(token interface{}) bool {
	switch x := token.(type) {
	case string:
		return strings.TrimSpace(x) != ""
	case []interface{}:
		for _, item := range x {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				return true
			}
		}
	case []string:
		for _, s := range x {
			if strings.TrimSpace(s) != "" {
				return true
			}
		}
	}
	return false
}

func tuicConfigHasUsers(opts map[string]interface{}) bool {
	if opts == nil {
		return false
	}
	users, ok := opts["users"].(map[string]interface{})
	if !ok || len(users) == 0 {
		return false
	}
	for _, pw := range users {
		if s, ok := pw.(string); ok && strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

// naiveNetworksFromOpts normalizes a Naive listener's `network` field.
// Missing/empty means the documented default: tcp only.
func naiveNetworksFromOpts(opts map[string]interface{}) (nets []string, hasUDP, hasTCP bool) {
	if opts == nil {
		return nil, false, true
	}
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			return
		}
		nets = append(nets, v)
	}
	switch raw := opts["network"].(type) {
	case []interface{}:
		for _, item := range raw {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, item := range raw {
			add(item)
		}
	case string:
		add(raw)
	}
	if len(nets) == 0 {
		return nets, false, true
	}
	for _, n := range nets {
		switch n {
		case "udp":
			hasUDP = true
		case "tcp":
			hasTCP = true
		}
	}
	return nets, hasUDP, hasTCP
}
