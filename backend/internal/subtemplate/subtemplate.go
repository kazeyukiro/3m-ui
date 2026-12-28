package subtemplate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/netutil"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

const (
	settingKey     = "subscription_profile_templates"
	maxContentSize = 2 << 20
)

// Item is one subscription profile template. Built-in presets are read-only
// presets; user-created records can carry a download SourceURL and AutoHours.
type Item struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Content   string    `json:"content"`
	Builtin   bool      `json:"builtin"`
	SourceURL string    `json:"source_url,omitempty"`
	AutoHours int       `json:"auto_hours,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	LastFetch time.Time `json:"last_fetch,omitempty"`
	LastError string    `json:"last_error,omitempty"`
}

// Stats describes what template sanitization changed.
type Stats struct {
	RemovedProxies   int `json:"removed_proxies"`
	RemovedProviders int `json:"removed_providers"`
	NodeGroups       int `json:"node_groups"`
	Groups           int `json:"groups"`
	Rules            int `json:"rules"`
}

type stateDisk struct {
	ActiveID string `json:"active_id"`
	Custom   []Item `json:"custom"`
}

var (
	builtinIDs = map[string]bool{
		"builtin-cn": true, "builtin-ru": true, "builtin-ir": true,
		"builtin-myclash": true, "builtin-echs": true, "builtin-yixuan": true,
	}
	groupTypes = map[string]bool{
		"select": true, "url-test": true, "fallback": true,
		"load-balance": true, "relay": true,
	}
	policyNames = map[string]bool{
		"DIRECT": true, "REJECT": true, "REJECT-DROP": true,
		"PASS": true, "COMPATIBLE": true, "GLOBAL": true,
	}
	httpClientFactory = func() *http.Client { return netutil.NewSafeHTTPClient(25 * time.Second) }
)

func builtInContent(variant string) string {
	if file, ok := externalBuiltins[variant]; ok {
		b, _ := builtinFiles.ReadFile(file)
		return string(b)
	}
	switch variant {
	case "builtin-ru":
		return builtinYAML(
			[]string{"8.8.8.8", "1.1.1.1"},
			[]string{"GEOIP,RU,DIRECT"},
		)
	case "builtin-ir":
		return builtinYAML(
			[]string{"8.8.8.8", "1.1.1.1"},
			[]string{"GEOIP,IR,DIRECT"},
		)
	default:
		return builtinYAML(
			[]string{"223.5.5.5", "119.29.29.29"},
			[]string{"GEOSITE,cn,DIRECT", "GEOIP,CN,DIRECT,no-resolve"},
		)
	}
}

func builtinYAML(nameservers []string, geoDirectRules []string) string {
	// Marshaling from a typed map avoids hand-indented YAML typos and keeps
	// include-all-proxies valid inside the stored skeleton.
	rules := []string{
		"GEOSITE,private,DIRECT",
		"GEOIP,private,DIRECT,no-resolve",
	}
	rules = append(rules, geoDirectRules...)
	rules = append(rules, "MATCH,PROXY")
	doc := map[string]interface{}{
		"mixed-port": 7890,
		"allow-lan":  false,
		"mode":       "rule",
		"ipv6":       true,
		"log-level":  "info",
		"dns": map[string]interface{}{
			"enable":        true,
			"ipv6":          true,
			"enhanced-mode": "fake-ip",
			"fake-ip-range": "198.18.0.1/16",
			"nameserver":    nameservers,
			"fallback":      []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"},
		},
		"proxy-groups": []map[string]interface{}{
			{
				"name": "PROXY", "type": "select",
				"proxies":             []string{"AUTO", "DIRECT"},
				"include-all-proxies": true,
			},
			{
				"name": "AUTO", "type": "url-test",
				"url":                 "http://www.gstatic.com/generate_204",
				"interval":            300,
				"include-all-proxies": true,
			},
		},
		"rules": rules,
	}
	b, _ := yaml.Marshal(doc)
	return string(b)
}

func builtins() []Item {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return []Item{
		{ID: "builtin-cn", Name: "内置模板：中国直连 (CN)", Content: builtInContent("builtin-cn"), Builtin: true, UpdatedAt: now},
		{ID: "builtin-ru", Name: "内置模板：俄罗斯直连 (RU)", Content: builtInContent("builtin-ru"), Builtin: true, UpdatedAt: now},
		{ID: "builtin-ir", Name: "内置模板：伊朗直连 (IR)", Content: builtInContent("builtin-ir"), Builtin: true, UpdatedAt: now},
		{ID: "builtin-myclash", Name: "内置模板：MyClash 全量分流 (MyClash)", Content: builtInContent("builtin-myclash"), Builtin: true, UpdatedAt: now},
		{ID: "builtin-echs", Name: "内置模板：echs-top 分流 (echs-top/proxy)", Content: builtInContent("builtin-echs"), Builtin: true, UpdatedAt: now},
		{ID: "builtin-yixuan", Name: "内置模板：YiXuan 地区分流 (YiXuanZX/rules)", Content: builtInContent("builtin-yixuan"), Builtin: true, UpdatedAt: now},
	}
}

func loadState(db *gorm.DB) (stateDisk, error) {
	var st stateDisk
	if db == nil || !db.Migrator().HasTable(&models.PanelSetting{}) {
		return st, nil
	}
	var rows []models.PanelSetting
	if err := db.Where("key = ?", settingKey).Limit(1).Find(&rows).Error; err != nil {
		return st, err
	}
	if len(rows) == 0 || strings.TrimSpace(rows[0].Value) == "" {
		return st, nil
	}
	err := jsonUnmarshal([]byte(rows[0].Value), &st)
	return st, err
}

func saveState(db *gorm.DB, st stateDisk) error {
	if db == nil || !db.Migrator().HasTable(&models.PanelSetting{}) {
		return errors.New("panel_settings table is not available")
	}
	raw, err := jsonMarshal(st)
	if err != nil {
		return err
	}
	var row models.PanelSetting
	var existing []models.PanelSetting
	if err := db.Unscoped().Where("key = ?", settingKey).Limit(1).Find(&existing).Error; err != nil {
		return err
	}
	if len(existing) > 0 {
		row = existing[0]
		row.Value = string(raw)
		row.DeletedAt = gorm.DeletedAt{}
		return db.Unscoped().Save(&row).Error
	}
	return db.Create(&models.PanelSetting{Key: settingKey, Value: string(raw)}).Error
}

// ListAll returns built-in presets followed by user templates and the active ID.
func ListAll(db *gorm.DB) ([]Item, string, error) {
	st, err := loadState(db)
	if err != nil {
		return nil, "", err
	}
	out := append(builtins(), st.Custom...)
	return out, st.ActiveID, nil
}

func findItem(db *gorm.DB, id string) (Item, error) {
	st, err := loadState(db)
	if err != nil {
		return Item{}, err
	}
	for _, it := range st.Custom {
		if it.ID == id {
			return it, nil
		}
	}
	for _, b := range builtins() {
		if b.ID == id {
			return b, nil
		}
	}
	return Item{}, fmt.Errorf("subscription template %q not found", id)
}

// Sanitize strips embedded nodes/providers from a Mihomo profile and turns
// groups that referenced concrete nodes into include-all-proxies groups.
func Sanitize(content string) (string, Stats, []string, error) {
	var st Stats
	var warnings []string
	if len(content) == 0 || len(content) > maxContentSize {
		return "", st, nil, errors.New("template content must be non-empty and at most 2 MiB")
	}
	var doc map[string]interface{}
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return "", st, nil, fmt.Errorf("template is not valid YAML: %w", err)
	}
	if doc == nil {
		return "", st, nil, errors.New("template must be a YAML mapping")
	}
	if p, ok := doc["proxies"].([]interface{}); ok {
		st.RemovedProxies = len(p)
	}
	delete(doc, "proxies")
	if _, ok := doc["proxy-providers"]; ok {
		if m, ok := doc["proxy-providers"].(map[string]interface{}); ok {
			st.RemovedProviders = len(m)
		}
		st.RemovedProviders = maxInt(st.RemovedProviders, 1)
		delete(doc, "proxy-providers")
	}
	delete(doc, "listeners")

	rawGroups, _ := doc["proxy-groups"].([]interface{})
	groupNames := map[string]bool{}
	for _, raw := range rawGroups {
		if m, ok := raw.(map[string]interface{}); ok {
			if n, _ := m["name"].(string); strings.TrimSpace(n) != "" {
				groupNames[strings.TrimSpace(n)] = true
			}
		}
	}
	cleanGroups := make([]map[string]interface{}, 0, len(rawGroups))
	for _, raw := range rawGroups {
		g, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := g["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return "", st, nil, errors.New("template contains a proxy group with empty name")
		}
		typ, _ := g["type"].(string)
		typ = strings.ToLower(strings.TrimSpace(typ))
		if typ == "" {
			typ = "select"
		}
		if !groupTypes[typ] {
			warnings = append(warnings, fmt.Sprintf("group %q has unsupported type %q and was skipped", name, typ))
			continue
		}
		g["name"] = name
		g["type"] = typ
		origInclude, _ := g["include-all-proxies"].(bool)
		removedConcrete := 0
		keptRefs := make([]string, 0)
		seenRef := map[string]bool{}
		if refs, ok := g["proxies"].([]interface{}); ok {
			for _, r := range refs {
				s, ok := r.(string)
				if !ok || strings.TrimSpace(s) == "" {
					continue
				}
				s = strings.TrimSpace(s)
				upper := strings.ToUpper(s)
				if policyNames[upper] {
					s = upper
				} else if !groupNames[s] {
					removedConcrete++
					continue
				}
				if !seenRef[s] {
					seenRef[s] = true
					keptRefs = append(keptRefs, s)
				}
			}
		}
		if len(keptRefs) > 0 {
			g["proxies"] = keptRefs
		} else {
			delete(g, "proxies")
		}
		includeAll := origInclude || removedConcrete > 0 || (len(keptRefs) == 0 && groupTypes[typ])
		if includeAll {
			g["include-all-proxies"] = true
			st.NodeGroups++
		} else {
			delete(g, "include-all-proxies")
		}
		for _, fk := range []string{"filter", "exclude-filter"} {
			if fv, ok := g[fk].(string); ok && strings.TrimSpace(fv) != "" {
				if _, err := regexp.Compile(fv); err != nil {
					return "", st, nil, fmt.Errorf("group %q %s is not a valid Go-compatible regexp: %w", name, fk, err)
				}
			}
		}
		cleanGroups = append(cleanGroups, g)
	}
	if len(cleanGroups) == 0 {
		cleanGroups = []map[string]interface{}{{
			"name": "PROXY", "type": "select", "include-all-proxies": true,
		}}
		st.NodeGroups++
		warnings = append(warnings, "template had no usable proxy groups; a default PROXY group was added")
	}
	doc["proxy-groups"] = cleanGroups
	st.Groups = len(cleanGroups)

	rules := make([]string, 0)
	if rr, ok := doc["rules"].([]interface{}); ok {
		for _, r := range rr {
			if s, ok := r.(string); ok && strings.TrimSpace(s) != "" {
				rules = append(rules, strings.TrimSpace(s))
			}
		}
	}
	if len(rules) == 0 {
		gname, _ := cleanGroups[0]["name"].(string)
		rules = []string{"MATCH," + gname}
	}
	st.Rules = len(rules)
	doc["rules"] = rules

	cleaned, err := yaml.Marshal(doc)
	if err != nil {
		return "", st, nil, err
	}
	return string(cleaned), st, warnings, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// FetchURL downloads a template over HTTP(S) through the SSRF-guarded client.
func FetchURL(ctx context.Context, rawURL string, client *http.Client) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("template source URL must be a valid http(s) URL")
	}
	if client == nil {
		client = httpClientFactory()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "3m-ui-template-fetcher/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download template: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download template: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxContentSize+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxContentSize {
		return "", errors.New("downloaded template exceeds 2 MiB limit")
	}
	cleaned, _, _, err := Sanitize(string(body))
	if err != nil {
		return "", err
	}
	return cleaned, nil
}

// RenderIntoDocument applies the active (or override) template to an already
// built Mihomo client document containing `proxies`. Returns false when no
// template is active so default client generation remains untouched.
func RenderIntoDocument(db *gorm.DB, doc map[string]interface{}, overrideID string) (bool, error) {
	st, err := loadState(db)
	if err != nil {
		return false, err
	}
	id := strings.TrimSpace(overrideID)
	if id == "" {
		id = strings.TrimSpace(st.ActiveID)
	}
	if id == "" {
		return false, nil
	}
	var rec *Item
	for _, c := range st.Custom {
		if c.ID == id {
			cp := c
			rec = &cp
			break
		}
	}
	if rec == nil {
		for _, b := range builtins() {
			if b.ID == id {
				bb := b
				rec = &bb
				break
			}
		}
	}
	if rec == nil {
		return false, fmt.Errorf("active subscription template %q does not exist", id)
	}

	// Opportunistic background refresh for linked templates when due.
	if rec.SourceURL != "" && rec.AutoHours > 0 && !rec.Builtin {
		interval := time.Duration(rec.AutoHours) * time.Hour
		if rec.LastFetch.IsZero() || time.Since(rec.LastFetch) >= interval {
			scheduleRefresh(db, rec.ID)
		}
	}

	return renderContentInto(doc, rec.Content)
}

func renderContentInto(doc map[string]interface{}, content string) (bool, error) {
	var tpl map[string]interface{}
	if err := yaml.Unmarshal([]byte(content), &tpl); err != nil {
		return false, err
	}
	proxiesRaw, _ := doc["proxies"].([]interface{})
	if proxiesRaw == nil {
		if typed, ok := doc["proxies"].([]map[string]interface{}); ok {
			for _, p := range typed {
				proxiesRaw = append(proxiesRaw, map[string]interface{}(p))
			}
		}
	}
	type nodeInfo struct {
		name, typ string
	}
	nodes := make([]nodeInfo, 0, len(proxiesRaw))
	knownGroupNames := map[string]bool{}
	if gs, ok := tpl["proxy-groups"].([]interface{}); ok {
		for _, g := range gs {
			if m, ok := g.(map[string]interface{}); ok {
				n, _ := m["name"].(string)
				knownGroupNames[n] = true
			}
		}
	}
	for _, p := range proxiesRaw {
		if m, ok := p.(map[string]interface{}); ok {
			n, _ := m["name"].(string)
			t, _ := m["type"].(string)
			if n != "" {
				nodes = append(nodes, nodeInfo{name: n, typ: t})
			}
		}
	}

	rawGroups, _ := tpl["proxy-groups"].([]interface{})
	outGroups := make([]interface{}, 0, len(rawGroups))
	for _, g := range rawGroups {
		gm, ok := g.(map[string]interface{})
		if !ok {
			continue
		}
		nc := deepCopyMap(gm)
		includeAll, _ := nc["include-all-proxies"].(bool)
		delete(nc, "include-all-proxies")
		merged := make([]string, 0)
		seen := map[string]bool{}
		if refs, ok := nc["proxies"].([]interface{}); ok {
			for _, r := range refs {
				if s, ok := r.(string); ok && !seen[s] {
					seen[s] = true
					merged = append(merged, s)
				}
			}
		}
		if includeAll {
			var reFilter, reExclude *regexp.Regexp
			if fs, ok := nc["filter"].(string); ok && fs != "" {
				reFilter, _ = regexp.Compile(fs)
			}
			if es, ok := nc["exclude-filter"].(string); ok && es != "" {
				reExclude, _ = regexp.Compile(es)
			}
			excludeTypes := map[string]bool{}
			switch et := nc["exclude-type"].(type) {
			case string:
				excludeTypes[et] = true
			case []interface{}:
				for _, v := range et {
					if s, ok := v.(string); ok {
						excludeTypes[s] = true
					}
				}
			}
			delete(nc, "filter")
			delete(nc, "exclude-filter")
			delete(nc, "exclude-type")
			for _, n := range nodes {
				if excludeTypes[n.typ] {
					continue
				}
				if reFilter != nil && !reFilter.MatchString(n.name) {
					continue
				}
				if reExclude != nil && reExclude.MatchString(n.name) {
					continue
				}
				if !seen[n.name] {
					seen[n.name] = true
					merged = append(merged, n.name)
				}
			}
		}
		anyRefs := make([]interface{}, 0, len(merged))
		for _, m := range merged {
			anyRefs = append(anyRefs, m)
		}
		if len(anyRefs) == 0 {
			// Mihomo rejects a group whose proxies list is empty (or absent).
			// A filter that matches none of the subscriber nodes must still
			// leave a valid group, and REJECT avoids accidental direct leaks.
			anyRefs = append(anyRefs, "REJECT")
		}
		nc["proxies"] = anyRefs
		outGroups = append(outGroups, nc)
	}
	rules, _ := tpl["rules"].([]interface{})
	if len(rules) == 0 {
		rules = []interface{}{"MATCH,DIRECT"}
	}

	// Start from the existing doc, overlay template settings (dns/tun/sniffer/
	// rule-providers/etc.), and replace proxies/proxy-groups/rules. Template
	// nodes and proxy-providers are stripped during Sanitize.
	for k := range doc {
		delete(doc, k)
	}
	for k, v := range tpl {
		switch k {
		case "proxies", "proxy-groups", "rules", "proxy-providers", "listeners":
			continue
		default:
			doc[k] = v
		}
	}
	doc["mixed-port"] = valueOrDefault(doc["mixed-port"], 7890)
	if _, ok := doc["mode"]; !ok {
		doc["mode"] = "rule"
	}
	doc["proxies"] = proxiesRaw
	doc["proxy-groups"] = outGroups
	doc["rules"] = rules
	return true, nil
}

func valueOrDefault(v interface{}, fallback interface{}) interface{} {
	if v == nil {
		return fallback
	}
	return v
}

func deepCopyMap(m map[string]interface{}) map[string]interface{} {
	b, _ := yaml.Marshal(m)
	var out map[string]interface{}
	_ = yaml.Unmarshal(b, &out)
	return out
}

var (
	refreshMu   sync.Mutex
	refreshing  = map[string]bool{}
	refreshHook = func(db *gorm.DB, id string) { go refreshOne(db, id) }
)

func scheduleRefresh(db *gorm.DB, id string) {
	refreshMu.Lock()
	if refreshing[id] {
		refreshMu.Unlock()
		return
	}
	refreshing[id] = true
	refreshMu.Unlock()
	refreshHook(db, id)
}

func refreshOne(db *gorm.DB, id string) {
	defer func() {
		refreshMu.Lock()
		delete(refreshing, id)
		refreshMu.Unlock()
	}()
	_, _, _, _ = RefreshFromLink(context.Background(), db, id)
}

// RefreshFromLink downloads the linked template URL, sanitizes it, and stores
// it on the custom record.
func RefreshFromLink(ctx context.Context, db *gorm.DB, id string) (Item, Stats, []string, error) {
	st, err := loadState(db)
	if err != nil {
		return Item{}, Stats{}, nil, err
	}
	idx := -1
	for i := range st.Custom {
		if st.Custom[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Item{}, Stats{}, nil, errors.New("template is not a custom linked template")
	}
	raw, err := fetchRawURL(ctx, st.Custom[idx].SourceURL, httpClientFactory())
	if err != nil {
		st.Custom[idx].LastError = err.Error()
		_ = saveState(db, st)
		return Item{}, Stats{}, nil, err
	}
	cleaned, stats, warns, err := Sanitize(raw)
	if err != nil {
		st.Custom[idx].LastError = err.Error()
		_ = saveState(db, st)
		return Item{}, Stats{}, nil, err
	}
	now := time.Now().UTC()
	st.Custom[idx].Content = cleaned
	st.Custom[idx].LastFetch = now
	st.Custom[idx].UpdatedAt = now
	st.Custom[idx].LastError = ""
	if err := saveState(db, st); err != nil {
		return Item{}, Stats{}, nil, err
	}
	return st.Custom[idx], stats, warns, nil
}

func fetchRawURL(ctx context.Context, rawURL string, client *http.Client) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("template source URL must be a valid http(s) URL")
	}
	if client == nil {
		client = httpClientFactory()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "3m-ui-template-fetcher/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download template: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download template: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxContentSize+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxContentSize {
		return "", errors.New("downloaded template exceeds 2 MiB limit")
	}
	return string(body), nil
}

// RegisterRoutes exposes authenticated subscription template management under
// an authenticated API group (mounted at /api/v1/sub-templates).
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	rg.GET("", func(c *gin.Context) {
		items, active, err := ListAll(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"active_id": active, "templates": items})
	})
	rg.POST("/active", func(c *gin.Context) {
		var body struct {
			ID string `json:"id"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
			return
		}
		id := strings.TrimSpace(body.ID)
		st, err := loadState(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if id != "" {
			if _, err := findItem(db, id); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
		st.ActiveID = id
		if err := saveState(db, st); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"active_id": id})
	})
	rg.POST("/fetch-url", func(c *gin.Context) {
		var body struct {
			URL string `json:"url" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "url is required"})
			return
		}
		raw, err := fetchRawURL(c.Request.Context(), body.URL, httpClientFactory())
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		cleaned, stats, warns, err := Sanitize(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"content": cleaned, "stats": stats, "warnings": warns})
	})
	rg.POST("", func(c *gin.Context) {
		var body struct {
			Name      string `json:"name" binding:"required"`
			Content   string `json:"content"`
			SourceURL string `json:"source_url"`
			AutoHours int    `json:"auto_hours"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" || len(name) > 128 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name must be 1..128 characters"})
			return
		}
		if body.AutoHours < 0 || body.AutoHours > 24*30 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auto_hours must be 0..720 (0 disables auto refresh)"})
			return
		}
		content := body.Content
		now := time.Now().UTC()
		var lastFetch time.Time
		if strings.TrimSpace(body.SourceURL) != "" && strings.TrimSpace(content) == "" {
			raw, err := fetchRawURL(c.Request.Context(), body.SourceURL, httpClientFactory())
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			content = raw
			lastFetch = now
		}
		cleaned, stats, warns, err := Sanitize(content)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		st, err := loadState(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		id := newTemplateID(st)
		item := Item{
			ID: id, Name: name, Content: cleaned,
			SourceURL: strings.TrimSpace(body.SourceURL), AutoHours: body.AutoHours,
			UpdatedAt: now, LastFetch: lastFetch,
		}
		st.Custom = append(st.Custom, item)
		if err := saveState(db, st); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"template": item, "stats": stats, "warnings": warns})
	})
	rg.PUT("/:id", func(c *gin.Context) {
		id := c.Param("id")
		if builtinIDs[id] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "built-in templates are read-only; create a custom template instead"})
			return
		}
		var body struct {
			Name      string `json:"name" binding:"required"`
			Content   string `json:"content" binding:"required"`
			SourceURL string `json:"source_url"`
			AutoHours int    `json:"auto_hours"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name and content are required"})
			return
		}
		cleaned, stats, warns, err := Sanitize(body.Content)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		st, err := loadState(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		found := false
		for i := range st.Custom {
			if st.Custom[i].ID == id {
				st.Custom[i].Name = strings.TrimSpace(body.Name)
				st.Custom[i].Content = cleaned
				st.Custom[i].SourceURL = strings.TrimSpace(body.SourceURL)
				st.Custom[i].AutoHours = body.AutoHours
				st.Custom[i].UpdatedAt = time.Now().UTC()
				found = true
				c.JSON(http.StatusOK, gin.H{"template": st.Custom[i], "stats": stats, "warnings": warns})
				break
			}
		}
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"error": "template not found"})
			return
		}
		if err := saveState(db, st); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	})
	rg.DELETE("/:id", func(c *gin.Context) {
		id := c.Param("id")
		if builtinIDs[id] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "built-in templates cannot be deleted"})
			return
		}
		st, err := loadState(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		out := make([]Item, 0, len(st.Custom))
		removed := false
		for _, it := range st.Custom {
			if it.ID == id {
				removed = true
				continue
			}
			out = append(out, it)
		}
		if !removed {
			c.JSON(http.StatusNotFound, gin.H{"error": "template not found"})
			return
		}
		st.Custom = out
		if st.ActiveID == id {
			st.ActiveID = ""
		}
		if err := saveState(db, st); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	rg.POST("/:id/fetch", func(c *gin.Context) {
		it, stats, warns, err := RefreshFromLink(c.Request.Context(), db, c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"template": it, "stats": stats, "warnings": warns})
	})
}

func newTemplateID(st stateDisk) string {
	// Short readable IDs that never collide with builtins.
	for n := 1; ; n++ {
		id := fmt.Sprintf("custom-%d", n)
		exists := false
		for _, c := range st.Custom {
			if c.ID == id {
				exists = true
				break
			}
		}
		if !exists {
			return id
		}
	}
}
