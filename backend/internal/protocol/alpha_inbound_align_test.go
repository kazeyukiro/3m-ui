package protocol

import "testing"

func TestAlphaInboundFieldsSurviveCompile(t *testing.T) {
	reg := DefaultCompileRegistry()
	cases := []struct {
		protocol string
		config   map[string]interface{}
		want     []string
	}{
		{"hysteria2", map[string]interface{}{"max-idle-time": 12000, "cwnd": 32, "udp-mtu": 1200, "initial-stream-receive-window": 1000}, []string{"max-idle-time", "cwnd", "udp-mtu", "initial-stream-receive-window"}},
		{"tuic-v5", map[string]interface{}{"cwnd": 16}, []string{"cwnd"}},
		{"mieru", map[string]interface{}{"transport": "TCP", "tcp-idle-timeout": 60}, []string{"tcp-idle-timeout"}},
		{"trusttunnel", map[string]interface{}{"network": []interface{}{"tcp", "udp"}, "cwnd": 24}, []string{"cwnd"}},
		{"shadowquic", map[string]interface{}{"mux-option": map[string]interface{}{"padding": true}}, []string{"mux-option"}},
		{"http", map[string]interface{}{"reality-config": map[string]interface{}{"dest": "www.un.org:443"}}, []string{"reality-config"}},
		{"mixed", map[string]interface{}{"udp": true}, []string{"type"}},
		{"tunnel", map[string]interface{}{"network": []interface{}{"tcp"}, "target": "127.0.0.1:9"}, []string{"network", "target"}},
		{"hysteria2-realm", map[string]interface{}{"token": "realm-token", "max-realms": 8}, []string{"token", "max-realms"}},
	}
	for _, tc := range cases {
		out, err := reg.Compile(CompileInput{Name: "n", Protocol: tc.protocol, Listen: "127.0.0.1", Port: 18000, Config: tc.config})
		if err != nil {
			t.Fatalf("%s compile: %v", tc.protocol, err)
		}
		for _, key := range tc.want {
			if _, ok := out[key]; !ok {
				t.Fatalf("%s compiled config missing %s: %#v", tc.protocol, key, out)
			}
		}
	}
}
