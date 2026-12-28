package subtemplate

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestAllBuiltinsSanitizeAndRender(t *testing.T) {
	ids := []string{"builtin-cn", "builtin-ru", "builtin-ir", "builtin-myclash", "builtin-echs", "builtin-yixuan"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			content := builtInContent(id)
			if content == "" {
				t.Fatalf("no content for %s", id)
			}
			cleaned, stats, warns, err := Sanitize(content)
			if err != nil {
				t.Fatalf("Sanitize failed: %v", err)
			}
			if len(warns) != 0 {
				t.Fatalf("unexpected sanitize warnings: %v", warns)
			}
			if stats.RemovedProxies != 0 || stats.RemovedProviders != 0 {
				t.Fatalf("built-in template contains embedded nodes/providers: %+v", stats)
			}
			var doc map[string]interface{}
			if err := yaml.Unmarshal([]byte(cleaned), &doc); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"proxies", "proxy-providers", "listeners", "external-controller"} {
				if _, has := doc[key]; has {
					t.Fatalf("forbidden key %s", key)
				}
			}
			for _, key := range []string{"rules", "proxy-groups"} {
				if _, has := doc[key]; !has {
					t.Fatalf("missing %s", key)
				}
			}
			_, hasRP := doc["rule-providers"]
			if strings.HasPrefix(id, "builtin-myclash") || strings.HasPrefix(id, "builtin-echs") || strings.HasPrefix(id, "builtin-yixuan") {
				if !hasRP {
					t.Fatal("missing rule-providers")
				}
			}
			groups, _ := doc["proxy-groups"].([]interface{})
			if stats.Groups != len(groups) {
				t.Fatalf("group count changed during sanitize: %d vs %d", stats.Groups, len(groups))
			}
			groupNames := map[string]bool{}
			for _, raw := range groups {
				g := raw.(map[string]interface{})
				groupNames[g["name"].(string)] = true
				for _, fk := range []string{"filter", "exclude-filter"} {
					if v, _ := g[fk].(string); v != "" {
						if _, err := regexp.Compile(v); err != nil {
							t.Fatalf("group %v %s=%q is not Go regexp: %v", g["name"], fk, v, err)
						}
					}
				}
			}
			ruleProviders, _ := doc["rule-providers"].(map[string]interface{})
			subRules, _ := doc["sub-rules"].(map[string]interface{})
			for name := range subRules {
				groupNames[name] = true
			}
			rules, _ := doc["rules"].([]interface{})
			for _, raw := range rules {
				rule, _ := raw.(string)
				last := rule[strings.LastIndex(rule, ",")+1:]
				if last == "no-resolve" {
					parts := strings.Split(rule, ",")
					last = strings.TrimSpace(parts[len(parts)-2])
				}
				if !groupNames[last] && !policyNames[strings.ToUpper(last)] && !strings.HasPrefix(last, "no-resolve") {
					t.Fatalf("rule %q references unknown policy/group %q", rule, last)
				}
				for _, m := range regexp.MustCompile(`RULE-SET,([^,)]+)`).FindAllStringSubmatch(rule, -1) {
					if _, ok := ruleProviders[m[1]]; !ok {
						t.Fatalf("rule %q references unknown rule-provider %q", rule, m[1])
					}
				}
			}
			// Render with subscriber nodes and verify they reach an include-all-proxies group.
			sub := sampleDoc()
			applied, err := renderContentInto(sub, content)
			if err != nil || !applied {
				t.Fatalf("render failed: %v", err)
			}
			b, _ := yaml.Marshal(sub)
			rendered := string(b)
			for _, node := range []string{"node-hk-1", "node-us-1"} {
				if !strings.Contains(rendered, node) {
					t.Fatalf("subscriber node %s missing from rendered document", node)
				}
			}
			if strings.Contains(rendered, "include-all-proxies") {
				t.Fatal("include-all-proxies leaked into rendered document")
			}
		})
	}
}

func TestAllBuiltinIDsInList(t *testing.T) {
	items, _, err := ListAll(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("expected 6 built-in templates, got %d", len(items))
	}
}
