package converter

import (
	"strings"
	"testing"
)

// sing-box 官方 naive outbound (configuration/outbound/naive) 是唯一事实来源：
//   - 字段：username / password / quic / quic_congestion_control / tls
//   - tls 只支持 server_name / certificate / certificate_path / ech
//   - quic_congestion_control ∈ {bbr, bbr2, cubic, reno}
//   - 真机 sing-box check 证实 naive outbound 强制 TLS（无 tls 即 FATAL
//     "TLS required"），故 Mihomo 明文 protocol:http 节点无法表达，跳过导出。
//
// 这些测试锁住 naive 节点的 sing-box 订阅导出行为，防止回归到"跳过 naive"
// 或写入 sing-box 不认识的字段（会让整份订阅被内核拒绝）。

func naiveProxy(protocol string) map[string]interface{} {
	p := map[string]interface{}{
		"type": "naive", "name": "naive-1", "server": "example.com", "port": 443,
		"username": "alice", "password": "secret",
	}
	if protocol != "" {
		p["protocol"] = protocol
	}
	return p
}

func TestSingboxNaiveHTTPSWithSelfSignedCert(t *testing.T) {
	p := naiveProxy("")
	p["sni"] = "example.com"
	p["ca"] = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"

	ob, tag := mihomoProxyToSingbox(p)
	if ob == nil {
		t.Fatal("naive must be exported to sing-box subscription (native outbound)")
	}
	if tag != "naive-1" {
		t.Fatalf("tag = %q, want naive-1", tag)
	}
	if ob["type"] != "naive" || ob["server"] != "example.com" || ob["server_port"] != 443 {
		t.Fatalf("unexpected base outbound: %#v", ob)
	}
	if ob["username"] != "alice" || ob["password"] != "secret" {
		t.Fatalf("credentials not exported: %#v", ob)
	}
	if _, ok := ob["quic"]; ok {
		t.Fatalf("https naive must not set quic: %#v", ob["quic"])
	}
	tls, ok := ob["tls"].(map[string]interface{})
	if !ok {
		t.Fatalf("naive https requires tls object: %#v", ob)
	}
	if tls["enabled"] != true {
		t.Fatalf("tls.enabled must be true: %#v", tls)
	}
	if tls["server_name"] != "example.com" {
		t.Fatalf("tls.server_name = %#v", tls["server_name"])
	}
	cert, _ := tls["certificate"].(string)
	if !strings.Contains(cert, "BEGIN CERTIFICATE") {
		t.Fatalf("self-signed ca must map to tls.certificate: %#v", tls["certificate"])
	}
	assertNaiveTLSFieldsOnly(t, tls)
}

func TestSingboxNaiveQUICAndCongestion(t *testing.T) {
	p := naiveProxy("quic")
	p["sni"] = "example.com"
	p["congestion-controller"] = "bbr_meta_v2" // Mihomo value -> sing-box bbr2

	ob, _ := mihomoProxyToSingbox(p)
	if ob == nil {
		t.Fatal("quic naive must be exported")
	}
	if ob["quic"] != true {
		t.Fatalf("quic must be true: %#v", ob)
	}
	if ob["quic_congestion_control"] != "bbr2" {
		t.Fatalf("quic_congestion_control = %#v, want bbr2", ob["quic_congestion_control"])
	}
	tls, ok := ob["tls"].(map[string]interface{})
	if !ok || tls["enabled"] != true {
		t.Fatalf("quic naive requires tls.enabled=true: %#v", ob["tls"])
	}
	assertNaiveTLSFieldsOnly(t, tls)
}

// http 明文 naive 在 sing-box 里无法表达（强制 TLS），必须跳过。
func TestSingboxNaivePlaintextHTTPSkipped(t *testing.T) {
	ob, _ := mihomoProxyToSingbox(naiveProxy("http"))
	if ob != nil {
		t.Fatalf("plaintext naive (protocol:http) must be skipped for sing-box, got %#v", ob)
	}
}

func TestSingboxNaiveCongestionMapping(t *testing.T) {
	cases := map[string]string{
		"bbr":         "bbr",
		"bbr2":        "bbr2",
		"bbr_meta_v2": "bbr2",
		"cubic":       "cubic",
		"reno":        "reno",
		"new_reno":    "reno",
		"BBR":         "bbr",
		"bogus":       "",
		"":            "",
	}
	for in, want := range cases {
		if got := singboxNaiveCongestion(in); got != want {
			t.Errorf("singboxNaiveCongestion(%q) = %q, want %q", in, got, want)
		}
	}
}

// assertNaiveTLSFieldsOnly 确保 naive 的 tls 只含 sing-box 官方支持的字段，
// 不夹带通用 buildSingboxTLS 会生成的 alpn/utls/reality/insecure 等。
func assertNaiveTLSFieldsOnly(t *testing.T, tls map[string]interface{}) {
	t.Helper()
	allowed := map[string]bool{
		"enabled": true, "server_name": true, "certificate": true,
		"certificate_path": true, "ech": true,
	}
	for k := range tls {
		if !allowed[k] {
			t.Errorf("naive tls must not carry field %q (value %#v)", k, tls[k])
		}
	}
}
