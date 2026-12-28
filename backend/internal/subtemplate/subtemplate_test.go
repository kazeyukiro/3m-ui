package subtemplate

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gopkg.in/yaml.v3"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&models.PanelSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func sampleDoc() map[string]interface{} {
	return map[string]interface{}{
		"mode": "rule",
		"proxies": []map[string]interface{}{
			{"name": "node-hk-1", "type": "ss"},
			{"name": "node-us-1", "type": "vless"},
		},
		"proxy-groups": []interface{}{},
		"rules":        []string{"MATCH,PROXY"},
	}
}

func TestBuiltinsRenderValidMihomoDocument(t *testing.T) {
	for _, id := range []string{"builtin-cn", "builtin-ru", "builtin-ir"} {
		doc := sampleDoc()
		applied, err := renderContentInto(doc, builtInContent(id))
		if err != nil || !applied {
			t.Fatalf("%s render failed: %v", id, err)
		}
		b, _ := yaml.Marshal(doc)
		var back map[string]interface{}
		if err := yaml.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		// PROXY select must contain AUTO, DIRECT plus both subscription nodes.
		groups := back["proxy-groups"].([]interface{})
		proxyGroup := groups[0].(map[string]interface{})
		refs := proxyGroup["proxies"].([]interface{})
		if len(refs) != 4 {
			t.Fatalf("%s PROXY refs = %v, want 4", id, refs)
		}
		if _, hasInclude := proxyGroup["include-all-proxies"]; hasInclude {
			t.Fatalf("include-all-proxies must be expanded")
		}
	}
}

func TestSanitizeStripsNodesAndExpandsGroups(t *testing.T) {
	raw := `
mixed-port: 7891
proxy-providers:
  evil: {type: http, url: "https://evil.example/sub"}
proxies:
  - {name: stranger-node, type: ss, server: 1.2.3.4, port: 8388, cipher: aes-256-gcm, password: x}
proxy-groups:
  - name: Selector
    type: select
    proxies: [stranger-node, DIRECT]
  - name: DirectOnly
    type: select
    proxies: [DIRECT]
rules:
  - MATCH,Selector
`
	cleaned, stats, _, err := Sanitize(raw)
	if err != nil {
		t.Fatal(err)
	}
	if stats.RemovedProxies != 1 || stats.RemovedProviders != 1 || stats.NodeGroups != 1 || stats.Groups != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	doc := sampleDoc()
	applied, err := renderContentInto(doc, cleaned)
	if err != nil || !applied {
		t.Fatalf("render: %v", err)
	}
	if doc["mixed-port"] != 7891 {
		t.Fatalf("template mixed-port lost: %v", doc["mixed-port"])
	}
	groups := doc["proxy-groups"].([]interface{})
	sel := groups[0].(map[string]interface{})
	refs := sel["proxies"].([]interface{})
	// DIRECT kept + 2 user nodes; stranger-node must be gone.
	if len(refs) != 3 {
		t.Fatalf("cleaned selector refs = %v", refs)
	}
	if strings.Contains(strings.Join(mustStrings(refs), ","), "stranger") {
		t.Fatal("stranger node leaked into rendered subscription")
	}
}

func TestTemplateLinkFetchAndActiveFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("proxy-groups:\n  - {name: Main, type: select}\nrules: [MATCH,Main]\n"))
	}))
	defer srv.Close()
	// Override SSRF-guarded client with loopback test client.
	orig := httpClientFactory
	httpClientFactory = func() *http.Client { return srv.Client() }
	defer func() { httpClientFactory = orig }()

	db := openTestDB(t)
	raw, err := fetchRawURL(t.Context(), srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	cleaned, stats, _, err := Sanitize(raw)
	if err != nil || stats.NodeGroups != 1 {
		t.Fatalf("sanitize linked template: %+v err=%v", stats, err)
	}
	st := stateDisk{ActiveID: "custom-1", Custom: []Item{{ID: "custom-1", Name: "remote", Content: cleaned, SourceURL: srv.URL, AutoHours: 12}}}
	if err := saveState(db, st); err != nil {
		t.Fatal(err)
	}
	// Activate builtin directly through state save and render override.
	doc := sampleDoc()
	applied, err := RenderIntoDocument(db, doc, "builtin-ru")
	if err != nil || !applied {
		t.Fatalf("override render: %v", err)
	}
	items, _, err := ListAll(db)
	if err != nil || len(items) != 7 {
		t.Fatalf("expected 6 builtins + 1 custom, got %d", len(items))
	}
	j, _ := json.Marshal(items)
	if len(j) == 0 {
		t.Fatal("marshal failed")
	}
}

func mustStrings(in []interface{}) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestRenderEmptyFilterFallback(t *testing.T) {
	tpl := `proxy-groups:
  - {name: PROXY, type: select, include-all-proxies: true}
  - {name: JP, type: select, include-all-proxies: true, filter: '(?i)日本|JP'}
rules:
  - MATCH,PROXY
`
	doc := sampleDoc()
	applied, err := renderContentInto(doc, tpl)
	if err != nil || !applied {
		t.Fatalf("render: %v", err)
	}
	groups := doc["proxy-groups"].([]interface{})
	jp := groups[1].(map[string]interface{})
	refs, _ := jp["proxies"].([]interface{})
	if len(refs) != 1 || refs[0] != "REJECT" {
		t.Fatalf("expected REJECT fallback for unmatched filter, got %v", refs)
	}
}
