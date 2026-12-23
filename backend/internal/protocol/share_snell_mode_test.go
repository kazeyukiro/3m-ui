package protocol

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSnellShareClientYAMLCarriesV6Mode(t *testing.T) {
	share, err := (GenericCompiler{kind: "snell"}).BuildShare(ShareInput{
		Node: NodeModel{
			Name:       "s6",
			PublicHost: "example.com",
			Port:       "14443",
			Generic:    map[string]interface{}{"version": float64(6), "mode": "unshaped", "psk": "1234567890123456"},
		},
		User: UserCred{Password: "1234567890123456"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal([]byte(share.ClientYAML), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Proxies) != 1 || doc.Proxies[0]["mode"] != "unshaped" {
		t.Fatalf("snell share YAML missing v6 mode: %s", share.ClientYAML)
	}

	share5, err := (GenericCompiler{kind: "snell"}).BuildShare(ShareInput{
		Node: NodeModel{
			Name:       "s5",
			PublicHost: "example.com",
			Port:       "14444",
			Generic:    map[string]interface{}{"version": 5, "mode": "unshaped", "psk": "1234567890123456"},
		},
		User: UserCred{Password: "1234567890123456"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(share5.ClientYAML), &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Proxies[0]["mode"]; ok {
		t.Fatalf("v5 share YAML must not include mode: %s", share5.ClientYAML)
	}
}
