package converter

import (
	"testing"
)

func TestShadowrocketNaiveQUICFields(t *testing.T) {
	cases := []struct {
		name       string
		proxy      map[string]interface{}
		wantProto  string
		wantQUIC   bool
		wantHasQ   bool
		wantMarked bool
	}{
		{
			name: "udp-only already protocol quic",
			proxy: map[string]interface{}{
				"name": "naive-udp", "type": "naive", "server": "example.com", "port": 443,
				"protocol": "quic",
			},
			wantProto: "quic", wantQUIC: true, wantHasQ: true,
		},
		{
			name: "tcp+udp marked from listener",
			proxy: map[string]interface{}{
				"name": "naive-both", "type": "naive", "server": "example.com", "port": 443,
				shadowrocketNaiveQUICKey: true,
			},
			wantProto: "quic", wantQUIC: true, wantHasQ: true,
		},
		{
			name: "tcp-only unchanged",
			proxy: map[string]interface{}{
				"name": "naive-tcp", "type": "naive", "server": "example.com", "port": 443,
			},
		},
		{
			name: "remote without protocol quic unchanged",
			proxy: map[string]interface{}{
				"name": "naive-remote", "type": "naive", "server": "example.com", "port": 443,
				"protocol": "https",
			},
			wantProto: "https",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := buildShadowrocketYAML([]map[string]interface{}{tc.proxy}, nil)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			proxies := parseShadowrocketYAML(t, raw)
			if len(proxies) != 1 {
				t.Fatalf("want 1 proxy, got %d\n%s", len(proxies), raw)
			}
			p := proxies[0]
			if _, ok := p[shadowrocketNaiveQUICKey]; ok {
				t.Fatalf("internal mark leaked:\n%s", raw)
			}
			gotProto, _ := p["protocol"].(string)
			if gotProto != tc.wantProto {
				t.Fatalf("protocol=%q want %q\n%s", gotProto, tc.wantProto, raw)
			}
			q, has := p["quic"]
			if has != tc.wantHasQ {
				t.Fatalf("quic present=%v want %v\n%s", has, tc.wantHasQ, raw)
			}
			if tc.wantHasQ {
				b, ok := q.(bool)
				if !ok || b != tc.wantQUIC {
					t.Fatalf("quic=%#v want %v\n%s", q, tc.wantQUIC, raw)
				}
			}
		})
	}
}
