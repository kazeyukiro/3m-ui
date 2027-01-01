package converter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	mihomocfg "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// PageNode is one node displayed on the subscription HTML info page.
// URI is an existing share link. When there is no share link, URI is empty and
// YAML contains the actual Mihomo proxy delivered by the subscription.
type PageNode struct {
	URI  string
	YAML string
	Name string
	Type string
	Meta string
}

type proxySourceGroup struct {
	kind     string
	listener models.Listener
	host     string
	creds    []user.Credential
	mirror   models.RemoteNodeMirror
	start    int
	end      int
}

type proxySourceTracker struct {
	groups []proxySourceGroup
}

func (t *proxySourceTracker) begin(start int, g proxySourceGroup) {
	if n := len(t.groups); n > 0 {
		t.groups[n-1].end = start
	}
	g.start = start
	g.end = start
	t.groups = append(t.groups, g)
}

func (t *proxySourceTracker) finish(end int) {
	if n := len(t.groups); n > 0 {
		t.groups[n-1].end = end
	}
}

// GenerateUserPageNodes lists every node of the default Mihomo subscription:
// local listeners, remote cluster mirrors and external subscriptions. Each
// node is paired with its own share link when one exists. Share links that
// only the URI subscription delivers (for example URI-only remote mirrors) are
// kept as well, so nothing previously shown on the page disappears.
func GenerateUserPageNodes(db *gorm.DB, pu models.ProxyUser, req *http.Request, gen URIGenerator) ([]PageNode, error) {
	tracker := &proxySourceTracker{}
	all, names, _, err := collectUserMihomoProxiesTracked(db, pu, req, tracker)
	if err != nil {
		return nil, err
	}
	tracker.finish(len(all))
	// Apply the same final transformations as GenerateUserRawConfig so the
	// page lists exactly the delivered nodes and never exposes server-only keys.
	stripShadowrocketNaiveQUICMarks(all)
	var visual *mihomocfg.VisualConfig
	if v, err := mihomocfg.GetVisualConfig(db); err == nil {
		visual = &v
	}
	if visual != nil && len(visual.Proxies) > 0 && len(all) > 0 {
		tracker.begin(len(all), proxySourceGroup{kind: "visual"})
		all, _ = mergeVisualProxiesForClient(all, names, visual.Proxies)
		tracker.finish(len(all))
	}
	for i := range all {
		sanitizeClientProxyMap(all[i])
	}
	if visual != nil {
		applyClientSubscriptionDialFlags(all, visual)
	}
	out := make([]PageNode, 0, len(all))
	for i := range tracker.groups {
		g := &tracker.groups[i]
		var uris []string
		switch g.kind {
		case "local":
			if gen != nil {
				generated, genErr := listenerShareURIs(g.listener, g.host, g.creds, gen)
				if genErr == nil {
					uris = splitPageURIs(generated)
				}
			}
		case "remote":
			uris = splitPageURIs(appendRemoteShareURIs([]models.RemoteNodeMirror{g.mirror}, nil))
		}
		out = append(out, pairPageNodes(g, all[g.start:g.end], uris)...)
	}
	return out, nil
}

func splitPageURIs(entries []string) []string {
	var out []string
	for _, entry := range entries {
		for line := range strings.SplitSeq(entry, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

func pairPageNodes(g *proxySourceGroup, proxies []map[string]interface{}, uris []string) []PageNode {
	matched := make([]int, len(proxies))
	used := make([]bool, len(uris))
	for i := range matched {
		matched[i] = -1
	}
	take := func(i, j int) {
		matched[i] = j
		used[j] = true
	}
	info := make([]pageURIInfo, len(uris))
	for j, u := range uris {
		info[j] = inspectPageURI(u)
	}
	if len(proxies) == 1 && len(uris) == 1 {
		take(0, 0)
	} else {
		// A local listener or remote mirror can export several entries.
		// Prefer exact names, then identical endpoints, within this source only.
		for i, p := range proxies {
			name := pageValue(p, "name")
			for j := range uris {
				if used[j] || info[j].name == "" {
					continue
				}
				if info[j].name == name || (g.kind == "remote" && "R"+itoaU(g.mirror.RemoteServerID)+"-"+info[j].name == name) {
					take(i, j)
					break
				}
			}
		}
		for i, p := range proxies {
			if matched[i] >= 0 {
				continue
			}
			server, port := pageValue(p, "server"), pageValue(p, "port")
			candidates := []int{}
			for j := range uris {
				if !used[j] && server != "" && strings.EqualFold(info[j].host, server) && info[j].port == port {
					candidates = append(candidates, j)
				}
			}
			for _, j := range candidates {
				if pageURICredentialMatches(p, info[j]) {
					take(i, j)
					break
				}
			}
			if matched[i] < 0 && len(candidates) == 1 && pageTypesCompatible(pageValue(p, "type"), info[candidates[0]].scheme) {
				// Only use an endpoint match when no other unmatched proxy
				// shares that endpoint.
				unique := true
				for k, other := range proxies {
					if k != i && matched[k] < 0 && strings.EqualFold(pageValue(other, "server"), server) && pageValue(other, "port") == port {
						unique = false
						break
					}
				}
				if unique {
					take(i, candidates[0])
				}
			}
		}
	}

	out := make([]PageNode, 0, len(proxies)+len(uris))
	for i, p := range proxies {
		if j := matched[i]; j >= 0 {
			out = append(out, PageNode{URI: uris[j]})
			continue
		}
		out = append(out, yamlPageNode(p))
	}
	// Preserve URI-only deliveries, which the previous HTML page displayed.
	for j, u := range uris {
		if !used[j] {
			out = append(out, PageNode{URI: u})
		}
	}
	return out
}

func yamlPageNode(p map[string]interface{}) PageNode {
	clean := make(map[string]interface{}, len(p))
	for k, v := range p {
		if k == shadowrocketNaiveQUICKey {
			continue
		}
		clean[k] = v
	}
	var text string
	if raw, err := yaml.Marshal(map[string]interface{}{"proxies": []interface{}{normalizePageYAML(clean)}}); err == nil {
		text = strings.TrimSpace(string(raw))
	}
	var meta []string
	proto := strings.ToLower(pageValue(p, "protocol"))
	switch proto {
	case "quic":
		meta = append(meta, "QUIC")
	case "http":
		meta = append(meta, "HTTP")
	case "https":
		meta = append(meta, "HTTPS")
	}
	if len(meta) == 0 {
		if network := pageValue(p, "network"); network != "" {
			meta = append(meta, strings.ToUpper(network))
		}
	}
	return PageNode{
		YAML: text,
		Name: pageValue(p, "name"),
		Type: pageValue(p, "type"),
		Meta: strings.Join(meta, " · "),
	}
}

func normalizePageYAML(v interface{}) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = normalizePageYAML(val)
		}
		return out
	case map[interface{}]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = normalizePageYAML(val)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = normalizePageYAML(val)
		}
		return out
	default:
		return v
	}
}

func pageValue(p map[string]interface{}, key string) string {
	v, ok := p[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

type pageURIInfo struct {
	scheme   string
	name     string
	host     string
	port     string
	username string
	password string
}

func inspectPageURI(raw string) pageURIInfo {
	var info pageURIInfo
	i := strings.Index(raw, "://")
	if i <= 0 {
		return info
	}
	info.scheme = strings.ToLower(raw[:i])
	if j := strings.LastIndex(raw, "#"); j >= 0 {
		info.name = raw[j+1:]
		if decoded, err := url.QueryUnescape(info.name); err == nil {
			info.name = decoded
		} else if decoded, err := url.PathUnescape(info.name); err == nil {
			info.name = decoded
		}
		info.name = strings.TrimSpace(info.name)
	}
	if info.scheme == "vmess" {
		body := raw[i+3:]
		if j := strings.Index(body, "#"); j >= 0 {
			body = body[:j]
		}
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			data, err := enc.DecodeString(body)
			if err != nil {
				continue
			}
			var m map[string]interface{}
			if json.Unmarshal(data, &m) == nil {
				if info.name == "" {
					info.name = pageValue(m, "ps")
				}
				info.host = pageValue(m, "add")
				info.port = pageValue(m, "port")
				info.username = pageValue(m, "id")
				break
			}
		}
		return info
	}
	if u, err := url.Parse(raw); err == nil {
		info.host = u.Hostname()
		info.port = u.Port()
		if u.User != nil {
			info.username = u.User.Username()
			info.password, _ = u.User.Password()
		}
	}
	return info
}

func pageURICredentialMatches(p map[string]interface{}, info pageURIInfo) bool {
	if !pageTypesCompatible(pageValue(p, "type"), info.scheme) {
		return false
	}
	if id := pageValue(p, "uuid"); id != "" {
		return id == info.username
	}
	if username := pageValue(p, "username"); username != "" {
		if username != info.username {
			return false
		}
		pw := pageValue(p, "password")
		return pw == "" || pw == info.password
	}
	if pw := pageValue(p, "password"); pw != "" {
		return pw == info.username || pw == info.password
	}
	return false
}

func pageTypesCompatible(typ, scheme string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		switch s {
		case "hy2":
			return "hysteria2"
		case "shadowsocks":
			return "ss"
		}
		return s
	}
	return norm(typ) == norm(scheme)
}
