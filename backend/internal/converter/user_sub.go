package converter

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	mihomocfg "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/protocol"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// userBoundListeners returns enabled listeners bound to the proxy user together
// with the matching credential slice for each listener.
func userBoundListeners(db *gorm.DB, pu models.ProxyUser) ([]models.Listener, map[uint][]user.Credential, error) {
	var binds []models.ListenerUser
	if err := db.Where("proxy_user_id = ?", pu.ID).Find(&binds).Error; err != nil {
		return nil, nil, err
	}
	if len(binds) == 0 {
		return nil, nil, fmt.Errorf("user is not bound to any listener")
	}
	byListener, err := user.NewService(db).ActiveCredentialsByListener()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load credentials: %w", err)
	}
	listeners := make([]models.Listener, 0, len(binds))
	filtered := make(map[uint][]user.Credential, len(binds))
	bound := make(map[uint]bool, len(binds))
	for _, b := range binds {
		bound[b.ListenerID] = true
	}
	for _, b := range binds {
		var listener models.Listener
		if err := db.First(&listener, b.ListenerID).Error; err != nil {
			continue
		}
		if !listener.Enabled {
			continue
		}
		creds := byListener[listener.ID]
		match := make([]user.Credential, 0)
		for _, c := range creds {
			if c.UUID == pu.UUID || c.Username == pu.Username {
				match = append(match, c)
			}
		}
		// Listener is bound: always export it. Protocols whose auth lives in
		// Config (TUIC token/users, SS password, snell psk, …) often have no
		// panel-mirrored credential row matching this user UUID — skipping
		// them made subscription omit the node while per-node URI still worked.
		//
		// Only fall back to the listener-level credentials when the listener has
		// no bound users at all. When it does have bindings, creds is the slice
		// of *every* bound user; exporting it here would hand this subscriber
		// other users' UUIDs/passwords (e.g. after a credential_key rotation
		// made this user's password undecryptable). Fall through to the
		// per-user credential below instead.
		if len(match) == 0 && !bound[listener.ID] {
			match = append(match, creds...)
		}
		if len(match) == 0 {
			// Password is stored encrypted on ProxyUser; decrypt best-effort for
			// password-auth protocols. UUID-only schemes (VLESS/VMess) only need UUID.
			plain := ""
			if dec, err := security.Decrypt(pu.PasswordEncrypted); err == nil {
				plain = dec
			}
			match = append(match, user.Credential{
				Username: pu.Username,
				Password: plain,
				UUID:     pu.UUID,
			})
		}
		listeners = append(listeners, listener)
		filtered[listener.ID] = match
	}
	if len(listeners) == 0 {
		return nil, nil, fmt.Errorf("no exportable proxies for user")
	}
	return listeners, filtered, nil
}

// collectUserMihomoProxies collects all Mihomo proxy maps for one ProxyUser
// across bound local listeners, mirrored remote cluster nodes, and external
// Clash/Mihomo subscription links. Shared by both the Mihomo and Shadowrocket
// YAML subscription targets.
func collectUserMihomoProxies(db *gorm.DB, pu models.ProxyUser, req *http.Request) ([]map[string]interface{}, []string, []string, error) {
	return collectUserMihomoProxiesTracked(db, pu, req, nil)
}

// collectUserMihomoProxiesTracked is the shared collector. tracker is only
// non-nil for the HTML info page, which records the source of every proxy.
func collectUserMihomoProxiesTracked(db *gorm.DB, pu models.ProxyUser, req *http.Request, tracker *proxySourceTracker) ([]map[string]interface{}, []string, []string, error) {
	if db == nil {
		return nil, nil, nil, fmt.Errorf("database is not initialized")
	}
	if !user.IsCredentialActive(pu) {
		return nil, nil, nil, fmt.Errorf("user is not active")
	}
	listeners, filtered, err := userBoundListeners(db, pu)
	if err != nil && !strings.Contains(err.Error(), "not bound") && !strings.Contains(err.Error(), "no exportable") {
		return nil, nil, nil, err
	}
	if err != nil {
		listeners, filtered = nil, map[uint][]user.Credential{}
	}
	serverHost := ResolveServerAddress(config.Current(), req)

	var allProxies []map[string]interface{}
	var names []string
	var skipReasons []string
	for _, listener := range listeners {
		creds := filtered[listener.ID]
		host := ResolveListenerServer(config.Current(), req, listener)
		if host == "" {
			host = serverHost
		}
		if tracker != nil {
			tracker.begin(len(allProxies), proxySourceGroup{kind: "local", listener: listener, host: host, creds: creds})
		}
		// Primary Clash path: listenerToProxies (export TLS). If empty, Share
		// ClientYAML uses the same export.resolveShareTLS — not a second SNI policy.
		proxies, err := listenerToProxies(listener, host, creds)
		if err != nil || len(proxies) == 0 {
			pcreds := make([]protocol.UserCred, 0, len(creds))
			for _, c := range creds {
				pcreds = append(pcreds, protocol.UserCred{Username: c.Username, Password: c.Password, UUID: c.UUID})
			}
			if shares, err2 := protocol.ExportShares(listener, host, pcreds); err2 == nil {
				for _, sh := range shares {
					if maps := proxiesFromClientYAML(sh.ClientYAML, listener.Name, 0); len(maps) > 0 {
						proxies = append(proxies, maps...)
					}
				}
			}
			if len(proxies) == 0 {
				if err != nil {
					skipReasons = append(skipReasons, fmt.Sprintf("%s: %v", listener.Name, err))
				} else {
					skipReasons = append(skipReasons, fmt.Sprintf("%s: empty export", listener.Name))
				}
				continue
			}
			err = nil
		}
		if naiveListenerServesQUIC(listener) {
			for _, p := range proxies {
				p[shadowrocketNaiveQUICKey] = true
			}
		}
		// Naming: listenerToProxies already appends a per-user suffix when a
		// listener carries several users. Do NOT append the subscription username
		// unconditionally — that made the same node appear under three different
		// names across YAML / base64 / sing-box exports (P2-1). Only disambiguate
		// genuine collisions (e.g. mirrored/external nodes reusing a panel name).
		seen := map[string]int{}
		for _, p := range proxies {
			name, _ := p["name"].(string)
			if name == "" {
				continue
			}
			if seen[name] > 0 {
				name = fmt.Sprintf("%s-%s", name, pu.Username)
			}
			seen[name]++
			p["name"] = name
			names = append(names, name)
			allProxies = append(allProxies, p)
		}
	}
	// Merge mirrored remote cluster nodes bound to this user.
	if mirrors, mErr := loadBoundRemoteMirrors(db, pu.ID); mErr == nil && len(mirrors) > 0 {
		if tracker == nil {
			allProxies, names = appendRemoteProxyMaps(mirrors, allProxies, names)
		} else {
			for _, m := range mirrors {
				tracker.begin(len(allProxies), proxySourceGroup{kind: "remote", mirror: m})
				allProxies, names = appendRemoteProxyMaps([]models.RemoteNodeMirror{m}, allProxies, names)
			}
		}
	}
	if strings.TrimSpace(pu.ExternalLinks) != "" {
		externalStart := len(allProxies)
		allProxies, names = mergeExternalSubscriptionLinks(pu.ExternalLinks, allProxies, names)
		if tracker != nil && len(allProxies) > externalStart {
			tracker.begin(externalStart, proxySourceGroup{kind: "external"})
		}
	}
	return allProxies, names, skipReasons, nil
}

// GenerateUserRawConfig builds a multi-proxy Mihomo YAML for one ProxyUser
// across all bound enabled listeners (client subscription token).
func GenerateUserRawConfig(db *gorm.DB, pu models.ProxyUser, req *http.Request) ([]byte, error) {
	allProxies, names, skipReasons, err := collectUserMihomoProxies(db, pu, req)
	if err != nil {
		return nil, err
	}
	stripShadowrocketNaiveQUICMarks(allProxies)
	if len(allProxies) == 0 {
		if len(skipReasons) > 0 {
			return nil, fmt.Errorf("no exportable proxies for user (%s)", strings.Join(skipReasons, "; "))
		}
		return nil, fmt.Errorf("no exportable proxies for user")
	}
	var visual *mihomocfg.VisualConfig
	if v, err := mihomocfg.GetVisualConfig(db); err == nil {
		visual = &v
	}
	return yaml.Marshal(clientSubscriptionDocument(allProxies, names, visual))
}

// URIGenerator builds share links for a listener + credentials (injected to avoid import cycles).
type URIGenerator func(listener models.Listener, host string, credentials []user.Credential) ([]string, error)

// GenerateUserBase64Subscription returns the classic v2ray-style subscription body:
// share links (vless://, vmess://, trojan://, …) joined by newlines, then base64-encoded.
// v2rayNG / Hiddify / Streisand clients can import it.
func GenerateUserBase64Subscription(db *gorm.DB, pu models.ProxyUser, req *http.Request, gen URIGenerator) ([]byte, error) {
	links, err := userShareLinks(db, pu, req, gen)
	if err != nil {
		return nil, err
	}
	return []byte(EncodeBase64([]byte(strings.Join(links, "\n")))), nil
}

// GenerateUserShareLinks supplies individual URIs to native renderers without
// first encoding and decoding a v2ray subscription. A mirror may store several
// lines in a single entry, each of which needs its own compatibility check.
func GenerateUserShareLinks(db *gorm.DB, pu models.ProxyUser, req *http.Request, gen URIGenerator) ([]string, error) {
	entries, err := userShareLinks(db, pu, req, gen)
	if err != nil {
		return nil, err
	}
	links := make([]string, 0, len(entries))
	for _, entry := range entries {
		for line := range strings.SplitSeq(entry, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				links = append(links, line)
			}
		}
	}
	return links, nil
}

func userShareLinks(db *gorm.DB, pu models.ProxyUser, req *http.Request, gen URIGenerator) ([]string, error) {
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
		// A user may hold only remote cluster mirrors (no local listener).
		// The mirror merge below supplies the links; bail out later if empty.
		listeners, filtered = nil, map[uint][]user.Credential{}
	}
	serverHost := ResolveServerAddress(config.Current(), req)

	var links []string
	var skipReasons []string
	for _, listener := range listeners {
		creds := filtered[listener.ID]
		host := ResolveListenerServer(config.Current(), req, listener)
		if host == "" {
			host = serverHost
		}
		uris, err := listenerShareURIs(listener, host, creds, gen)
		if err != nil {
			skipReasons = append(skipReasons, fmt.Sprintf("%s: %v", listener.Name, err))
			continue
		}
		if len(uris) == 0 {
			skipReasons = append(skipReasons, fmt.Sprintf("%s: empty URI export", listener.Name))
			continue
		}
		for _, u := range uris {
			u = strings.TrimSpace(u)
			if u != "" {
				links = append(links, u)
			}
		}
	}
	if mirrors, mErr := loadBoundRemoteMirrors(db, pu.ID); mErr == nil && len(mirrors) > 0 {
		links = appendRemoteShareURIs(mirrors, links)
	}
	if len(links) == 0 {
		if len(skipReasons) > 0 {
			return nil, fmt.Errorf("no exportable share links for user (%s)", strings.Join(skipReasons, "; "))
		}
		return nil, fmt.Errorf("no exportable share links for user")
	}
	return links, nil
}

// Keep credential and TLS resolution identical for user and access-token links.
func listenerShareURIs(listener models.Listener, host string, creds []user.Credential, gen URIGenerator) ([]string, error) {
	uris, err := gen(listener, host, creds)
	if err == nil && len(uris) > 0 {
		return uris, nil
	}
	pcreds := make([]protocol.UserCred, 0, len(creds))
	for _, c := range creds {
		pcreds = append(pcreds, protocol.UserCred{Username: c.Username, Password: c.Password, UUID: c.UUID})
	}
	if shares, fallbackErr := protocol.ExportShareURIs(listener, host, pcreds); fallbackErr == nil && len(shares) > 0 {
		return shares, nil
	}
	return uris, err
}
