package protocol

import (
	"strings"
	"testing"
)

// The subscription exporter resolves the ShadowQUIC client SNI from
// jls-upstream. The single-node link must use the same value; otherwise one
// node produces two different links depending on where the operator copies it.
func TestShadowQUICShareSNIFollowsJLSUpstream(t *testing.T) {
	node := NodeModel{
		Name:       "sq",
		Protocol:   "shadowquic",
		PublicHost: "203.0.113.10",
		Port:       "23022",
		Enabled:    true,
		Generic: map[string]interface{}{
			"jls-upstream": map[string]interface{}{
				"addr": "www.microsoft.com:443",
				"sni":  "www.microsoft.com",
			},
			"alpn": []string{"h3"},
		},
	}

	share, err := (ShadowQUICCompiler{}).BuildShare(ShareInput{
		Node: node,
		User: UserCred{Username: "alice", Password: "secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(share.ClientYAML, "sni: www.microsoft.com") {
		t.Fatalf("client YAML should carry the JLS upstream SNI:\n%s", share.ClientYAML)
	}
}

func TestShadowQUICShareSNIFallsBackToUpstreamHost(t *testing.T) {
	node := NodeModel{
		Name:       "sq",
		Protocol:   "shadowquic",
		PublicHost: "203.0.113.10",
		Port:       "23022",
		Enabled:    true,
		Generic: map[string]interface{}{
			"jls-upstream": map[string]interface{}{"addr": "example.org:443"},
		},
	}

	share, err := (ShadowQUICCompiler{}).BuildShare(ShareInput{
		Node: node,
		User: UserCred{Username: "alice", Password: "secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(share.ClientYAML, "sni: example.org") {
		t.Fatalf("client YAML should fall back to the upstream host:\n%s", share.ClientYAML)
	}
}
