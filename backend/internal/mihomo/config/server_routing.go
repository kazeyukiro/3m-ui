package config

import (
	"encoding/json"
	"errors"
	"fmt"
	urlpkg "net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// serverRoutingName is the panel_settings / config fragment key for *serving*
// Mihomo rules (post-inbound egress). Distinct from visual-config, which only
// shapes client subscription YAML.
const serverRoutingName = "server-routing"

// ServerRoutingConfig controls how traffic leaves the VPS after hitting a
// listener — server-side Mihomo proxies, groups, and rules after traffic hits listeners.
// RuleProvider is one Mihomo rule-providers entry
// (https://wiki.metacubex.one/config/rule-providers/).
type RuleProvider struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`                // http | file | inline
	Behavior  string   `json:"behavior"`            // domain | ipcidr | classical
	Format    string   `json:"format,omitempty"`    // yaml | text | mrs (default yaml)
	URL       string   `json:"url,omitempty"`       // required when type=http
	Path      string   `json:"path,omitempty"`      // under Mihomo -d home; auto if empty
	Interval  int      `json:"interval,omitempty"`  // seconds; http update interval
	Proxy     string   `json:"proxy,omitempty"`     // download via this outbound (e.g. DIRECT)
	Payload   []string `json:"payload,omitempty"`   // inline only
	SizeLimit int      `json:"sizeLimit,omitempty"` // bytes; 0 = unlimited
}

type ServerRoutingConfig struct {
	DisabledOutboundNames []string     `json:"disabledOutboundNames,omitempty" yaml:"-"`
	Proxies               []ProxyEntry `json:"proxies" yaml:"proxies"`
	Groups                []GroupEntry `json:"proxyGroups" yaml:"proxy-groups"`
	Rules                 []string     `json:"rules" yaml:"rules"`
	WarpDomains           []string     `json:"warpDomains" yaml:"warp-domains,omitempty"`
	// WarpGlobal sends all non-exempt traffic via the WARP outbound (MATCH,WARP).
	// Cloudflare control-plane domains stay DIRECT so the tunnel can dial.
	WarpGlobal     bool            `json:"warpGlobal" yaml:"warp-global,omitempty"`
	RuleProviders  []RuleProvider  `json:"ruleProviders" yaml:"rule-providers,omitempty"`
	ProxyProviders []ProxyProvider `json:"proxyProviders,omitempty" yaml:"proxy-providers,omitempty"`
}

// ProxyProvider is a Mihomo http proxy-provider for server-side egress:
// the core downloads and refreshes an upstream subscription link itself.
type ProxyProvider struct {
	Name          string `json:"name" yaml:"-"`
	URL           string `json:"url" yaml:"url"`
	Interval      int    `json:"interval,omitempty" yaml:"interval,omitempty"` // seconds
	Proxy         string `json:"proxy,omitempty" yaml:"proxy,omitempty"`
	Filter        string `json:"filter,omitempty" yaml:"filter,omitempty"`
	ExcludeFilter string `json:"excludeFilter,omitempty" yaml:"-"`
	SizeLimit     int    `json:"sizeLimit,omitempty" yaml:"-"`
}

// DefaultServerRouting is pure direct egress (historical 3m-ui behaviour).
func DefaultServerRouting() ServerRoutingConfig {
	return ServerRoutingConfig{
		Proxies: nil,
		Groups:  nil,
		Rules:   []string{"MATCH,DIRECT"},
	}
}

func GetServerRouting(db *gorm.DB) (ServerRoutingConfig, error) {
	cfg := DefaultServerRouting()
	if db == nil {
		return cfg, nil
	}
	var row models.PanelSetting
	err := db.Where("key = ?", serverRoutingName).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Legacy: some installs may only have rules in a Config fragment.
		var frag models.Config
		if e2 := db.Where("name = ?", serverRoutingName).First(&frag).Error; e2 == nil && strings.TrimSpace(frag.Content) != "" {
			if e3 := yaml.Unmarshal([]byte(frag.Content), &cfg); e3 == nil {
				normalizeServerRouting(&cfg)
				return cfg, nil
			}
		}
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if strings.TrimSpace(row.Value) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(row.Value), &cfg); err != nil {
		return cfg, fmt.Errorf("parse server-routing: %w", err)
	}
	normalizeServerRouting(&cfg)
	return cfg, nil
}

func SaveServerRouting(db *gorm.DB, cfg ServerRoutingConfig) error {
	if db == nil {
		return fmt.Errorf("database is not initialized")
	}
	if len(cfg.ProxyProviders) > 0 {
		if err := ValidateProxyProviders(cfg.ProxyProviders, cfg); err != nil {
			return err
		}
	}
	normalizeServerRouting(&cfg)
	materializeWARPDomainRules(&cfg)
	normalizeServerRouting(&cfg) // ensure MATCH still present after materialize
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var row models.PanelSetting
	// Soft-deleted rows still hold UNIQUE(key); must Unscoped.
	err = db.Unscoped().Where("key = ?", serverRoutingName).First(&row).Error
	if err == nil {
		row.Value = string(raw)
		row.DeletedAt = gorm.DeletedAt{}
		return db.Unscoped().Save(&row).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err := db.Create(&models.PanelSetting{Key: serverRoutingName, Value: string(raw)}).Error; err != nil {
		var again models.PanelSetting
		if e2 := db.Unscoped().Where("key = ?", serverRoutingName).First(&again).Error; e2 == nil {
			again.Value = string(raw)
			again.DeletedAt = gorm.DeletedAt{}
			return db.Unscoped().Save(&again).Error
		}
		return err
	}
	return nil
}

// ServerRoutingUpdate is the routing editor's owned subset. Outbounds are
// managed separately so saving an older routing screen cannot erase them.
type ServerRoutingUpdate struct {
	Groups         *[]GroupEntry    `json:"proxyGroups"`
	Rules          *[]string        `json:"rules"`
	WarpDomains    *[]string        `json:"warpDomains"`
	WarpGlobal     *bool            `json:"warpGlobal"`
	RuleProviders  *[]RuleProvider  `json:"ruleProviders"`
	ProxyProviders *[]ProxyProvider `json:"proxyProviders"`
}

func UpdateServerRouting(db *gorm.DB, update ServerRoutingUpdate) error {
	return db.Transaction(func(tx *gorm.DB) error {
		sr, err := GetServerRouting(tx)
		if err != nil {
			return err
		}
		if update.Groups != nil {
			sr.Groups = *update.Groups
		}
		if update.Rules != nil {
			sr.Rules = *update.Rules
		}
		if update.WarpDomains != nil {
			sr.WarpDomains = *update.WarpDomains
		}
		if update.WarpGlobal != nil {
			sr.WarpGlobal = *update.WarpGlobal
		}
		if update.RuleProviders != nil {
			sr.RuleProviders = *update.RuleProviders
		}
		if update.ProxyProviders != nil {
			if err := ValidateProxyProviders(*update.ProxyProviders, sr); err != nil {
				return err
			}
			sr.ProxyProviders = *update.ProxyProviders
		}
		for _, p := range sr.Proxies {
			for _, group := range sr.Groups {
				if p.Name == group.Name {
					return ErrInvalidOutbound
				}
			}
		}
		if err := validateActiveOutboundReferences(tx, sr); err != nil {
			return err
		}
		return SaveServerRouting(tx, sr)
	})
}

func normalizeServerRouting(cfg *ServerRoutingConfig) {
	if cfg == nil {
		return
	}
	if len(cfg.Rules) == 0 {
		cfg.Rules = []string{"MATCH,DIRECT"}
		return
	}
	hasMatch := false
	for _, r := range cfg.Rules {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(r)), "MATCH,") {
			hasMatch = true
			break
		}
	}
	if !hasMatch {
		cfg.Rules = append(cfg.Rules, "MATCH,DIRECT")
	}
}

// warpDomainRule maps a panel domain line to a Mihomo rule string.
// Supported forms (payload is the rest after the first colon):
//
//	example.com          → DOMAIN-SUFFIX,example.com,TARGET
//	domain:example.com   → DOMAIN-SUFFIX,example.com,TARGET
//	full:example.com     → DOMAIN,example.com,TARGET
//	keyword:openai       → DOMAIN-KEYWORD,openai,TARGET
//	geosite:openai       → GEOSITE,openai,TARGET
//	GEOSITE:openai       → same (case-insensitive type)
//	DOMAIN-SUFFIX,x      → DOMAIN-SUFFIX,x,TARGET (if target missing)
func warpDomainRule(value, target string) string {
	value = strings.TrimSpace(value)
	if value == "" || target == "" {
		return ""
	}
	upper := strings.ToUpper(value)
	// Already a full 3-field rule.
	if strings.Count(value, ",") >= 2 {
		return value
	}
	// DOMAIN-SUFFIX,host or DOMAIN,host without target
	if strings.HasPrefix(upper, "DOMAIN,") || strings.HasPrefix(upper, "DOMAIN-SUFFIX,") || strings.HasPrefix(upper, "DOMAIN-KEYWORD,") || strings.HasPrefix(upper, "GEOSITE,") {
		return value + "," + target
	}
	prefix, payload, ok := strings.Cut(value, ":")
	if ok {
		switch strings.ToLower(strings.TrimSpace(prefix)) {
		case "domain":
			payload = strings.TrimPrefix(strings.TrimSpace(payload), ".")
			return "DOMAIN-SUFFIX," + payload + "," + target
		case "full":
			return "DOMAIN," + strings.TrimSpace(payload) + "," + target
		case "keyword":
			return "DOMAIN-KEYWORD," + strings.TrimSpace(payload) + "," + target
		case "geosite":
			return "GEOSITE," + strings.TrimSpace(payload) + "," + target
		}
	}
	value = strings.TrimPrefix(value, ".")
	return "DOMAIN-SUFFIX," + value + "," + target
}

// isManagedWARPDomainRule reports rules owned by the WARP domains list
// (DOMAIN / DOMAIN-SUFFIX / DOMAIN-KEYWORD / GEOSITE → WARP).
func isManagedWARPDomainRule(rule string) bool {
	rule = strings.TrimSpace(rule)
	if rule == "" {
		return false
	}
	parts := strings.Split(rule, ",")
	if len(parts) < 3 {
		return false
	}
	typ := strings.ToUpper(strings.TrimSpace(parts[0]))
	target := strings.TrimSpace(parts[len(parts)-1])
	// optional modifiers after target are rare; target is last field for simple rules
	if !strings.EqualFold(target, "WARP") {
		// allow trailing no-resolve etc: DOMAIN-SUFFIX,x,WARP,no-resolve
		ok := false
		for _, p := range parts[2:] {
			if strings.EqualFold(strings.TrimSpace(p), "WARP") {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	switch typ {
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "GEOSITE":
		return true
	default:
		return false
	}
}

// materializeWARPDomainRules puts domain-list rules at the front of Rules so the
// panel UI and API show the same lines that will be applied to Mihomo.
func materializeWARPDomainRules(cfg *ServerRoutingConfig) {
	if cfg == nil {
		return
	}
	managed := make([]string, 0, len(cfg.WarpDomains))
	for _, d := range cfg.WarpDomains {
		if line := warpDomainRule(d, "WARP"); line != "" {
			managed = append(managed, line)
		}
	}
	rest := make([]string, 0, len(cfg.Rules))
	for _, r := range cfg.Rules {
		r = strings.TrimSpace(r)
		if r == "" || isManagedWARPDomainRule(r) {
			continue
		}
		rest = append(rest, r)
	}
	cfg.Rules = append(managed, rest...)
}

// applyServerRouting writes proxies / groups / rules into the serving config map.
// warpProxy, when non-nil, is injected (or replaces same-name entry) as the WARP outbound.
func applyServerRouting(merged map[string]interface{}, sr ServerRoutingConfig, warpProxy map[string]interface{}) {
	normalizeServerRouting(&sr)
	enabled := make([]ProxyEntry, 0, len(sr.Proxies))
	for _, p := range sr.Proxies {
		if !slices.Contains(sr.DisabledOutboundNames, p.Name) {
			enabled = append(enabled, p)
		}
	}
	proxies := proxyEntriesToYAML(enabled)
	if warpProxy != nil {
		name, _ := warpProxy["name"].(string)
		if name == "" {
			name = "WARP"
			warpProxy["name"] = name
		}
		// Replace existing same-name proxy if present.
		out := make([]interface{}, 0, len(proxies)+1)
		replaced := false
		for _, p := range proxies {
			m, ok := p.(map[string]interface{})
			if ok {
				if n, _ := m["name"].(string); n == name {
					if !replaced {
						out = append(out, warpProxy)
					}
					replaced = true
					continue
				}
			}
			out = append(out, p)
		}
		if !replaced {
			out = append(out, warpProxy)
		}
		proxies = out
	}
	merged["proxies"] = proxies
	if len(sr.Groups) > 0 {
		merged["proxy-groups"] = groupEntriesToYAML(sr.Groups)
	} else {
		merged["proxy-groups"] = []interface{}{}
	}
	rules := make([]interface{}, 0, len(sr.Rules)+len(sr.WarpDomains)+8)
	warpName := "WARP"
	if warpProxy != nil {
		if n, _ := warpProxy["name"].(string); n != "" {
			warpName = n
		}
		// WireGuard control plane must stay DIRECT (avoid routing engage.* via WARP).
		rules = append(rules,
			"DOMAIN-SUFFIX,cloudflareclient.com,DIRECT",
			"DOMAIN-SUFFIX,cloudflare.com,DIRECT",
		)
	}
	// Managed WARP domain rules next.
	for _, d := range sr.WarpDomains {
		if line := warpDomainRule(d, warpName); line != "" {
			rules = append(rules, line)
		}
	}
	for _, r := range sr.Rules {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		// Domain-list rules are re-built from WarpDomains above — skip duplicates.
		if isManagedWARPDomainRule(r) {
			continue
		}
		// Drop MATCH lines when WarpGlobal rewrites the final catch-all.
		if sr.WarpGlobal && warpProxy != nil && strings.HasPrefix(strings.ToUpper(r), "MATCH,") {
			continue
		}
		rules = append(rules, r)
	}
	if sr.WarpGlobal && warpProxy != nil {
		rules = append(rules, "MATCH,"+warpName)
	} else if len(rules) == 0 {
		rules = []interface{}{"MATCH,DIRECT"}
	} else {
		hasMatch := false
		for _, r := range rules {
			s, _ := r.(string)
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(s)), "MATCH,") {
				hasMatch = true
				break
			}
		}
		if !hasMatch {
			rules = append(rules, "MATCH,DIRECT")
		}
	}
	merged["rules"] = rules
	applyRuleProviders(merged, sr.RuleProviders)
	applyProxyProviders(merged, sr.ProxyProviders)

	// Domain-based WARP egress only matches when metadata has a host name.
	// Many clients dial by IP after local DNS; enable sniffer (TLS SNI / HTTP Host)
	// and a minimal DNS so DOMAIN-SUFFIX / GEOSITE rules can hit.
	if warpProxy != nil && (len(sr.WarpDomains) > 0 || sr.WarpGlobal) {
		merged["mode"] = "rule"
		// Always refresh sniffer when WARP routing is active (override prior fragment).
		merged["sniffer"] = map[string]interface{}{
			"enable":               true,
			"parse-pure-ip":        true,
			"force-dns-mapping":    true,
			"override-destination": true,
			"sniff": map[string]interface{}{
				"TLS":  map[string]interface{}{"ports": []interface{}{443, 8443}},
				"HTTP": map[string]interface{}{"ports": []interface{}{80, "8080-8880"}},
			},
		}
		dns, _ := merged["dns"].(map[string]interface{})
		if dns == nil {
			dns = map[string]interface{}{}
		}
		// Force DNS on so GEOSITE / residual resolution can work on small hosts.
		dns["enable"] = true
		if dns["nameserver"] == nil {
			dns["nameserver"] = []interface{}{"1.1.1.1", "8.8.8.8"}
		}
		if dns["enhanced-mode"] == nil || dns["enhanced-mode"] == "" {
			// redir-host keeps real IPs (safer for inbound server than fake-ip).
			dns["enhanced-mode"] = "redir-host"
		}
		merged["dns"] = dns
	}
}

func ensureDirectBeforeMatch(merged map[string]interface{}, extra []string) {
	raw, _ := merged["rules"].([]interface{})
	if len(raw) == 0 {
		return
	}
	have := map[string]bool{}
	for _, r := range raw {
		if s, ok := r.(string); ok {
			have[strings.ToUpper(strings.TrimSpace(s))] = true
		}
	}
	insert := make([]interface{}, 0, len(extra))
	for _, e := range extra {
		if have[strings.ToUpper(strings.TrimSpace(e))] {
			continue
		}
		insert = append(insert, e)
	}
	if len(insert) == 0 {
		return
	}
	out := make([]interface{}, 0, len(raw)+len(insert))
	inserted := false
	for _, r := range raw {
		s, _ := r.(string)
		if !inserted && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(s)), "MATCH,") {
			out = append(out, insert...)
			inserted = true
		}
		out = append(out, r)
	}
	if !inserted {
		out = append(out, insert...)
	}
	merged["rules"] = out
}

// applyRuleProviders writes top-level rule-providers per MetaCubeX wiki.
func applyRuleProviders(merged map[string]interface{}, providers []RuleProvider) {
	if len(providers) == 0 {
		delete(merged, "rule-providers")
		return
	}
	out := make(map[string]interface{}, len(providers))
	for _, p := range providers {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(p.Type))
		if typ == "" {
			typ = "http"
		}
		behavior := strings.ToLower(strings.TrimSpace(p.Behavior))
		if behavior == "" {
			behavior = "classical"
		}
		format := strings.ToLower(strings.TrimSpace(p.Format))
		if format == "" {
			format = "yaml"
		}
		entry := map[string]interface{}{
			"type":     typ,
			"behavior": behavior,
		}
		if format != "yaml" || typ == "http" || typ == "file" {
			entry["format"] = format
		}
		switch typ {
		case "http":
			if u := strings.TrimSpace(p.URL); u != "" {
				entry["url"] = u
			}
			path := strings.TrimSpace(p.Path)
			if path == "" {
				// Relative to Mihomo -d home (SAFE_PATHS). Official docs allow omitting path
				// (url MD5 filename); we pin a stable path for operators.
				ext := format
				if ext == "" {
					ext = "yaml"
				}
				path = "./rule-providers/" + name + "." + ext
			}
			entry["path"] = path
			if p.Interval > 0 {
				entry["interval"] = p.Interval
			} else {
				entry["interval"] = 86400
			}
			if px := strings.TrimSpace(p.Proxy); px != "" {
				entry["proxy"] = px
			} else {
				entry["proxy"] = "DIRECT"
			}
			if p.SizeLimit > 0 {
				entry["size-limit"] = p.SizeLimit
			}
		case "file":
			path := strings.TrimSpace(p.Path)
			if path == "" {
				path = "./rule-providers/" + name + ".yaml"
			}
			entry["path"] = path
		case "inline":
			if len(p.Payload) > 0 {
				entry["payload"] = p.Payload
			}
		}
		out[name] = entry
	}
	if len(out) == 0 {
		delete(merged, "rule-providers")
		return
	}
	merged["rule-providers"] = out
}

func proxyEntriesToYAML(entries []ProxyEntry) []interface{} {
	out := make([]interface{}, 0, len(entries))
	for _, p := range entries {
		m := map[string]interface{}{
			"name":   p.Name,
			"type":   p.Type,
			"server": p.Server,
			"port":   p.Port,
		}
		for k, v := range p.Options {
			m[k] = v
		}
		out = append(out, m)
	}
	return out
}

func groupEntriesToYAML(entries []GroupEntry) []interface{} {
	out := make([]interface{}, 0, len(entries))
	for _, g := range entries {
		m := map[string]interface{}{
			"name": g.Name,
			"type": g.Type,
		}
		if len(g.Proxies) > 0 {
			m["proxies"] = g.Proxies
		} else if len(g.Use) == 0 && g.Type == "select" {
			// Never emit a bare group with neither proxies nor use: Mihomo would
			// fall back to COMPATIBLE (direct egress).
			m["proxies"] = []string{"REJECT"}
		}
		if len(g.Use) > 0 {
			m["use"] = g.Use
		}
		if g.EmptyFallback != "" {
			m["empty-fallback"] = g.EmptyFallback
		}
		if g.URL != "" {
			m["url"] = g.URL
		}
		if g.Interval > 0 {
			m["interval"] = g.Interval
		}
		out = append(out, m)
	}
	return out
}

var providerNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// ValidateProxyProviders checks subscription-source entries against existing
// outbounds/groups so Mihomo never receives ambiguous provider references.
func ValidateProxyProviders(providers []ProxyProvider, sr ServerRoutingConfig) error {
	existingNames := map[string]bool{
		"default": true, "DIRECT": true, "REJECT": true, "REJECT-DROP": true,
		"PASS": true, "COMPATIBLE": true, "GLOBAL": true, "PROXY": true,
	}
	for _, p := range sr.Proxies {
		existingNames[p.Name] = true
	}
	for _, g := range sr.Groups {
		existingNames[g.Name] = true
	}
	seen := make(map[string]bool)
	for i, p := range providers {
		p.Name = strings.TrimSpace(p.Name)
		if !providerNameRE.MatchString(p.Name) {
			return fmt.Errorf("%w: proxy provider name must match %s", ErrInvalidOutbound, providerNameRE.String())
		}
		if existingNames[p.Name] {
			return fmt.Errorf("%w: proxy provider name %q collides with a proxy/group/reserved name", ErrInvalidOutbound, p.Name)
		}
		if seen[p.Name] {
			return fmt.Errorf("%w: duplicate proxy provider name %q", ErrInvalidOutbound, p.Name)
		}
		seen[p.Name] = true
		u := strings.TrimSpace(p.URL)
		parsed, err := urlpkg.Parse(u)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("%w: proxy provider %q requires a valid http(s) URL", ErrInvalidOutbound, p.Name)
		}
		if p.Interval < 0 || p.Interval > 2592000 {
			return fmt.Errorf("%w: proxy provider %q interval must be 0..2592000 seconds", ErrInvalidOutbound, p.Name)
		}
		for _, reText := range []string{p.Filter, p.ExcludeFilter} {
			if reText == "" {
				continue
			}
			if len(reText) > 1024 || strings.ContainsAny(reText, "\r\n") {
				return fmt.Errorf("%w: proxy provider %q filter is invalid", ErrInvalidOutbound, p.Name)
			}
			if _, err := regexp.Compile(reText); err != nil {
				return fmt.Errorf("%w: proxy provider %q filter is not a valid regular expression", ErrInvalidOutbound, p.Name)
			}
		}
		providers[i] = p
	}
	return nil
}

func applyProxyProviders(merged map[string]interface{}, providers []ProxyProvider) {
	if len(providers) == 0 {
		delete(merged, "proxy-providers")
		return
	}
	out := make(map[string]interface{}, len(providers))
	for _, p := range providers {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		interval := p.Interval
		if interval <= 0 {
			interval = 86400
		}
		entry := map[string]interface{}{
			"type":       "http",
			"url":        strings.TrimSpace(p.URL),
			"interval":   interval,
			"path":       "./proxy-providers/" + name + ".yaml",
			"proxy":      "DIRECT",
			"size-limit": 10485760,
			"health-check": map[string]interface{}{
				"enable":   true,
				"url":      "http://www.gstatic.com/generate_204",
				"interval": 300,
			},
		}
		if strings.TrimSpace(p.Proxy) != "" {
			entry["proxy"] = strings.TrimSpace(p.Proxy)
		}
		if strings.TrimSpace(p.Filter) != "" {
			entry["filter"] = strings.TrimSpace(p.Filter)
		}
		// Exclude explicit DIRECT entries unless caller set a custom filter.
		if strings.TrimSpace(p.ExcludeFilter) != "" {
			entry["exclude-filter"] = strings.TrimSpace(p.ExcludeFilter)
		} else {
			entry["exclude-filter"] = `^(DIRECT|Direct|direct)$`
		}
		out[name] = entry
	}
	if len(out) == 0 {
		delete(merged, "proxy-providers")
		return
	}
	merged["proxy-providers"] = out
}
