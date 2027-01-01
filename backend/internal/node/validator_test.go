package node

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func validNode(protocol, config string) *models.Listener {
	return &models.Listener{Name: "test", Protocol: protocol, Type: protocol, Port: "443", BindAddress: "0.0.0.0", Enabled: true, Config: config}
}

func TestValidateNodeRejectsUnknownField(t *testing.T) {
	err := ValidateNode(validNode("vless", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001"}],"not-a-mihomo-field":true}`))
	if err == nil || !strings.Contains(err.Error(), "unsupported field") {
		t.Fatalf("expected unsupported field error, got %v", err)
	}
}
func TestValidateNodeRejectsTLSCertificateMismatch(t *testing.T) {
	err := ValidateNode(validNode("vless", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001"}],"certificate":"/tmp/server.crt"}`))
	if err == nil || !strings.Contains(err.Error(), "certificate and private-key together") {
		t.Fatalf("expected certificate pair error, got %v", err)
	}
}
func TestValidateNodeRejectsRealityAndCertificateTogether(t *testing.T) {
	err := ValidateNode(validNode("vless", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001"}],"certificate":"/tmp/server.crt","private-key":"/tmp/server.key","reality-config":{"dest":"example.com:443"}}`))
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive TLS modes") {
		t.Fatalf("expected TLS exclusivity error, got %v", err)
	}
}
func TestValidateNodeRejectsVmessFlow(t *testing.T) {
	err := ValidateNode(validNode("vmess", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001","flow":"xtls-rprx-vision"}]}`))
	if err == nil || !strings.Contains(err.Error(), "vmess listener users[0] does not support flow") {
		t.Fatalf("expected VMess flow error, got %v", err)
	}
}
func TestValidateNodeRejectsVlessAlterID(t *testing.T) {
	err := ValidateNode(validNode("vless", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001","alterId":0}]}`))
	if err == nil || !strings.Contains(err.Error(), "vless listener users[0] does not support alterId") {
		t.Fatalf("expected VLESS alterId error, got %v", err)
	}
}
func TestValidateNodeRejectsTuicV4V5Mix(t *testing.T) {
	err := ValidateNode(validNode("tuic", `{"users":{"00000000-0000-0000-0000-000000000001":"password"},"token":["TOKEN"]}`))
	if err == nil || !strings.Contains(err.Error(), "exactly one of users") {
		t.Fatalf("expected TUIC mode exclusivity error, got %v", err)
	}
}
func TestValidateNodeRejectsAnyTLSReality(t *testing.T) {
	err := ValidateNode(validNode("anytls", `{"users":{"u":"password"},"reality-config":{"dest":"example.com:443"}}`))
	if err == nil || !strings.Contains(err.Error(), "mihomo does not support REALITY on AnyTLS") {
		t.Fatalf("expected AnyTLS REALITY kernel-boundary error, got %v", err)
	}
}
func TestValidateNodeRejectsVmessXHTTP(t *testing.T) {
	err := ValidateNode(validNode("vmess", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001"}],"xhttp-config":{"path":"/x"}}`))
	if err == nil || !strings.Contains(err.Error(), "mihomo only supports XHTTP on VLESS") {
		t.Fatalf("expected VMess XHTTP kernel-boundary error, got %v", err)
	}
}
func TestValidateNodeRejectsTrojanXHTTP(t *testing.T) {
	err := ValidateNode(validNode("trojan", `{"users":[{"username":"u","password":"p"}],"xhttp-config":{"path":"/x"}}`))
	if err == nil || !strings.Contains(err.Error(), "mihomo only supports XHTTP on VLESS") {
		t.Fatalf("expected Trojan XHTTP kernel-boundary error, got %v", err)
	}
}
func TestValidateNodeAcceptsVlessReality(t *testing.T) {
	err := ValidateNode(validNode("vless", `{"users":[{"username":"u","uuid":"00000000-0000-0000-0000-000000000001"}],"reality-config":{"dest":"example.com:443","private-key":"key","short-id":["0123456789abcdef"],"server-names":["example.com"]}}`))
	if err != nil {
		t.Fatalf("expected valid VLESS Reality config, got %v", err)
	}
}
func TestValidateNodeAcceptsTuicV5(t *testing.T) {
	err := ValidateNode(validNode("tuic", `{"users":{"00000000-0000-0000-0000-000000000001":"password"}}`))
	if err != nil {
		t.Fatalf("expected valid TUIC V5 config, got %v", err)
	}
}

func TestValidateNodeGeneratesVlessClientCredentialWhenMissing(t *testing.T) {
	listener := validNode("vless", `{}`)
	if err := ValidateNode(listener); err != nil {
		t.Fatalf("expected empty VLESS config to be completed, got %v", err)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(listener.Config), &cfg); err != nil {
		t.Fatalf("generated config is invalid JSON: %v", err)
	}
	users, ok := cfg["users"].([]interface{})
	if !ok || len(users) != 1 {
		t.Fatalf("expected one generated VLESS user, got %#v", cfg["users"])
	}
	row, ok := users[0].(map[string]interface{})
	if !ok || row["username"] == "" || row["uuid"] == "" {
		t.Fatalf("generated VLESS credential is incomplete: %#v", users[0])
	}
}

// TestValidateNodeAcceptsTuicV5MapUsers verifies that tuic-v5 with the
// wiki-standard `users: {UUID: password}` map shape is accepted.
// Pre-fix this was rejected because mapUserProtocols omitted "tuic-v5",
// causing validateObject to fall through to the nested-schema check and
// fail with "field 'users' does not accept an object".
func TestValidateNodeAcceptsTuicV5MapUsers(t *testing.T) {
	err := ValidateNode(validNode("tuic-v5", `{"users":{"00000000-0000-0000-0000-000000000001":"password"},"certificate":"./server.crt","private-key":"./server.key","congestion-controller":"bbr","alpn":["h3"]}`))
	if err != nil {
		t.Fatalf("expected tuic-v5 with map users to validate, got: %v", err)
	}
}

// TestValidateNodeAcceptsTuicV4TokenArray verifies that tuic-v4 with the
// wiki-standard `token: [TOKEN]` array shape is accepted.
func TestValidateNodeAcceptsTuicV4TokenArray(t *testing.T) {
	err := ValidateNode(validNode("tuic-v4", `{"token":["T1","T2"],"certificate":"./server.crt","private-key":"./server.key","congestion-controller":"bbr","alpn":["h3"]}`))
	if err != nil {
		t.Fatalf("expected tuic-v4 with token array to validate, got: %v", err)
	}
}

// TestValidateNodeRejectsTuicV4WithUsers verifies that tuic-v4 with a
// `users` field is rejected — v4 is token-only per wiki.
func TestValidateNodeRejectsTuicV4WithUsers(t *testing.T) {
	err := ValidateNode(validNode("tuic-v4", `{"token":["T1"],"users":{"u":"p"}}`))
	if err == nil {
		t.Fatalf("expected tuic-v4-with-users rejection (must not set users OR unsupported field), got: nil")
	}
}

// TestValidateNodeRejectsTuicV5WithToken verifies that tuic-v5 with a
// `token` field is rejected — v5 is users-only per wiki.
func TestValidateNodeRejectsTuicV5WithToken(t *testing.T) {
	err := ValidateNode(validNode("tuic-v5", `{"users":{"u":"p"},"token":["T1"]}`))
	if err == nil {
		t.Fatalf("expected tuic-v5-with-token rejection (must not set token OR unsupported field), got: nil")
	}
}

func TestValidateProtocolSpecificSudokuOfficialValues(t *testing.T) {
	valid := []map[string]interface{}{
		{"aead-method": "chacha20-poly1305", "table-type": "prefer_ascii", "padding-rate": float64(0.2)},
		{"aead-method": "aes-128-gcm", "table-type": "up_entropy_down_ascii", "padding-rate": float64(0)},
		{"aead-method": "none"},
	}
	for i, cfg := range valid {
		if err := validateProtocolSpecific("sudoku", cfg); err != nil {
			t.Fatalf("valid Sudoku case %d rejected: %v", i, err)
		}
	}
	invalid := []map[string]interface{}{
		{"aead-method": "aes-256-gcm"},
		{"table-type": "invalid"},
		{"padding-rate": float64(1.5)},
		{"httpmask": map[string]interface{}{"mode": "invalid"}},
	}
	for i, cfg := range invalid {
		if err := validateProtocolSpecific("sudoku", cfg); err == nil {
			t.Fatalf("invalid Sudoku case %d unexpectedly accepted", i)
		}
	}
}

func TestValidateProtocolSpecificMieruAndTrustTunnel(t *testing.T) {
	if err := validateProtocolSpecific("mieru", map[string]interface{}{"users": map[string]interface{}{"alice": "secret"}, "transport": "TCP"}); err != nil {
		t.Fatal(err)
	}
	if err := validateProtocolSpecific("mieru", map[string]interface{}{"users": map[string]interface{}{"alice": "secret"}, "transport": "udp"}); err != nil {
		t.Fatal(err)
	}
	if err := validateProtocolSpecific("mieru", map[string]interface{}{"users": map[string]interface{}{"alice": "secret"}, "transport": "QUIC"}); err == nil {
		t.Fatal("expected invalid Mieru transport to be rejected")
	}
	if err := validateProtocolSpecific("trusttunnel", map[string]interface{}{"certificate": "cert", "private-key": "key", "network": []interface{}{"tcp", "udp"}}); err != nil {
		t.Fatal(err)
	}
	if err := validateProtocolSpecific("trusttunnel", map[string]interface{}{"certificate": "cert", "private-key": "key", "network": []interface{}{"tcp", "quic"}}); err == nil {
		t.Fatal("expected invalid TrustTunnel network to be rejected")
	}
}

func TestValidateProtocolSpecificHysteria2GeckoPacketSize(t *testing.T) {
	base := map[string]interface{}{
		"users":       map[string]interface{}{"alice": "secret"},
		"certificate": "cert",
		"private-key": "key",
	}
	with := func(extra map[string]interface{}) map[string]interface{} {
		cfg := map[string]interface{}{}
		for k, v := range base {
			cfg[k] = v
		}
		for k, v := range extra {
			cfg[k] = v
		}
		return cfg
	}
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "gecko", "obfs-password": "pw", "obfs-min-packet-size": float64(500), "obfs-max-packet-size": float64(1200),
	})); err != nil {
		t.Fatalf("valid gecko packet sizes rejected: %v", err)
	}
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "webrtc", "obfs-password": "pw",
	})); err != nil {
		t.Fatalf("valid webrtc obfs rejected: %v", err)
	}
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "webrtc",
	})); err == nil || !strings.Contains(err.Error(), "obfs-password") {
		t.Fatalf("webrtc without obfs-password must be rejected, got %v", err)
	}
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "webrtc", "obfs-password": "pw", "obfs-min-packet-size": float64(500),
	})); err == nil || !strings.Contains(err.Error(), "require obfs=gecko") {
		t.Fatalf("webrtc must not accept gecko packet sizes, got %v", err)
	}
	// mihomo only wires the two values into the gecko obfuscator.
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "salamander", "obfs-password": "pw", "obfs-min-packet-size": float64(500),
	})); err == nil || !strings.Contains(err.Error(), "require obfs=gecko") {
		t.Fatalf("expected packet size without gecko to be rejected, got %v", err)
	}
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "gecko", "obfs-password": "pw", "obfs-min-packet-size": float64(0),
	})); err == nil || !strings.Contains(err.Error(), "positive integer") {
		t.Fatalf("expected zero packet size to be rejected, got %v", err)
	}
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{
		"obfs": "gecko", "obfs-password": "pw", "obfs-min-packet-size": float64(1400), "obfs-max-packet-size": float64(1200),
	})); err == nil || !strings.Contains(err.Error(), "must not exceed") {
		t.Fatalf("expected inverted range to be rejected, got %v", err)
	}
	// mihomo switches on the exact string; "Gecko" would crash the core at startup.
	if err := validateProtocolSpecific("hysteria2", with(map[string]interface{}{"obfs": "Gecko"})); err == nil {
		t.Fatal("expected case-mismatched obfs to be rejected")
	}
}

func TestValidateNodeAcceptsHysteria2GeckoPacketSizes(t *testing.T) {
	cfg := `{"users":{"alice":"secret"},"certificate":"cert","private-key":"key","obfs":"gecko","obfs-password":"pw","obfs-min-packet-size":500,"obfs-max-packet-size":1200}`
	if err := ValidateNode(validNode("hysteria2", cfg)); err != nil {
		t.Fatalf("schema should accept gecko packet sizes: %v", err)
	}
}
