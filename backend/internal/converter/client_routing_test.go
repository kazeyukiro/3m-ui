package converter

import (
	"strings"
	"testing"

	mihomocfg "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"gopkg.in/yaml.v3"
)

func TestClientSubscriptionDocumentSplitRules(t *testing.T) {
	doc := clientSubscriptionDocument(
		[]map[string]interface{}{{"name": "n1", "type": "ss"}},
		[]string{"n1"},
		nil,
	)
	raw, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{
		"GEOIP,CN,DIRECT",
		"GEOSITE,cn,DIRECT",
		"MATCH,PROXY",
		"name: PROXY",
		"name: AUTO",
		"type: url-test",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestClientSubscriptionUsesVisualGroups(t *testing.T) {
	v := &mihomocfg.VisualConfig{
		Groups: []mihomocfg.GroupEntry{
			{Name: "香港", Type: "select", Proxies: []string{"DIRECT"}},
			{Name: "代理", Type: "select", Proxies: []string{"香港", "DIRECT"}},
			{Name: "AI", Type: "select", Proxies: []string{"香港", "DIRECT"}},
		},
		Rules: []string{
			"GEOSITE,cn,DIRECT",
			"GEOSITE,openai,AI",
			"MATCH,代理",
		},
	}
	doc := clientSubscriptionDocument(
		[]map[string]interface{}{{"name": "node-a", "type": "vless"}},
		[]string{"node-a"},
		v,
	)
	raw, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{
		"name: 香港",
		"name: 代理",
		"name: AI",
		"node-a",
		"MATCH,代理",
		"GEOSITE,openai,AI",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestClientSubscriptionIncludesVisualProxy(t *testing.T) {
	v := &mihomocfg.VisualConfig{
		Proxies: []mihomocfg.ProxyEntry{
			{Name: "EXTRA-OUT", Type: "ss", Server: "example.com", Port: 2408,
				Options: map[string]interface{}{"private-key": "x", "public-key": "y"}},
		},
		Rules: []string{"MATCH,EXTRA-OUT"},
	}
	doc := clientSubscriptionDocument(
		[]map[string]interface{}{{"name": "node-a", "type": "vless"}},
		[]string{"node-a"},
		v,
	)
	raw, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{"EXTRA-OUT", "ss", "MATCH,EXTRA-OUT", "node-a"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestDefaultAndExplicitDirectRouting(t *testing.T) {
	v := mihomocfg.DefaultVisualConfig()
	last := func() string {
		doc := clientSubscriptionDocument(nil, []string{"node"}, &v)
		rules := doc["rules"].([]string)
		return rules[len(rules)-1]
	}
	if got := last(); got != "MATCH,PROXY" {
		t.Fatalf("fresh layout: %s", got)
	}
	v.DefaultClientRules = false
	if got := last(); got != "MATCH,DIRECT" {
		t.Fatalf("explicit direct: %s", got)
	}
}

func TestClientRuleImportRoundTrip(t *testing.T) {
	for _, line := range []string{
		"IP-CIDR,10.0.0.0/8,DIRECT,src",
		"IP-CIDR,10.0.0.0/8,DIRECT,src,no-resolve",
		"GEOIP,cn,DIRECT,no-resolve",
		"AND,((NETWORK,TCP),(DST-PORT,80)),DIRECT",
		"DOMAIN-REGEX,foo{2,3},DIRECT",
	} {
		parsed := mihomocfg.ParseRulesText(line)
		if len(parsed.Issues) != 0 {
			t.Fatalf("import %q: %+v", line, parsed.Issues)
		}
		got := filterClientRules(parsed.Rules, nil, nil)
		if len(got) != 1 || got[0] != line {
			t.Fatalf("export %q: %v", line, got)
		}
	}
	got := filterClientRules([]string{"IP-CIDR,10.0.0.0/8,MISSING,src,no-resolve"}, nil, nil)
	if len(got) != 1 || got[0] != "IP-CIDR,10.0.0.0/8,DIRECT,src,no-resolve" {
		t.Fatal(got)
	}
}
