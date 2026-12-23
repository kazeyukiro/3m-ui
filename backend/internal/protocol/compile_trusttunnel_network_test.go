package protocol

import "testing"

// TrustTunnel listener network (tcp = HTTP/2, udp adds HTTP/3 QUIC) is a real
// inbound field in listener/inbound/trusttunnel.go, but clientOnlyListenerKey
// strips "network" for stream protocols. TrustTunnelCompiler must restore it.
func TestTrustTunnelCompilerPreservesNetwork(t *testing.T) {
	reg := DefaultCompileRegistry()

	out, err := reg.Compile(CompileInput{
		Name:     "tt-udp",
		Protocol: "trusttunnel",
		Port:     18443,
		Config:   map[string]interface{}{"network": []interface{}{"tcp", "udp"}},
	})
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	nets, ok := out["network"].([]string)
	if !ok || len(nets) != 2 || nets[0] != "tcp" || nets[1] != "udp" {
		t.Fatalf("network = %#v, want []string{\"tcp\", \"udp\"}", out["network"])
	}

	// Legacy string form is normalized to a slice.
	out, err = reg.Compile(CompileInput{
		Name:     "tt-legacy-str",
		Protocol: "trusttunnel",
		Port:     18444,
		Config:   map[string]interface{}{"network": "udp"},
	})
	if err != nil {
		t.Fatalf("compile legacy string failed: %v", err)
	}
	nets, ok = out["network"].([]string)
	if !ok || len(nets) != 1 || nets[0] != "udp" {
		t.Fatalf("legacy network = %#v, want []string{\"udp\"}", out["network"])
	}

	// Omitted network stays omitted so core defaults to ["tcp"].
	out, err = reg.Compile(CompileInput{
		Name:     "tt-default",
		Protocol: "trusttunnel",
		Port:     18445,
		Config:   map[string]interface{}{},
	})
	if err != nil {
		t.Fatalf("compile default failed: %v", err)
	}
	if _, present := out["network"]; present {
		t.Fatalf("network should be omitted when unset, got %#v", out["network"])
	}
}
