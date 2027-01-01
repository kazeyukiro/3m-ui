package converter

import (
	"strings"
	"testing"
)

// Strict-alignment tests (revision 2 of the official-docs fact baseline).
//
// Sources, transcribed verbatim:
//   Surge: manual.nssurge.com/policies/vless.html  (4-row matrix, XHTTP,
//          VLESS Encryption), plus vmess / trojan / shadowsocks / hysteria2 /
//          tuic / anytls / tls
//   Loon:  nsloon.app/docs/Node and nsloon.app/en/docs/Node
//
// Two rules are pinned everywhere below:
//   * a value outside a documented closed set degrades the WHOLE line
//     (renderer returns "" and the generator writes a comment);
//   * no parameter name or value is emitted unless the manual documents it.

// ---- Surge VLESS: official examples 5-7 (XHTTP / VLESS Encryption) --------

func TestStrict_SurgeVLESS_XHTTPReality(t *testing.T) {
	// Official example "Proxy-XHTTP": XHTTP + REALITY (stream-one over HTTP/2).
	n, err := parseShareURI("vless://2cae91b3-f85c-433b-88ee-a002b9ed6d61@1.2.3.4:443" +
		"?type=xhttp&path=/xhttp&sni=www.microsoft.com" +
		"&security=reality&pbk=dwrjY6KiAMPxKdlF7T4AWFXXBtsxeHCXtBQYeCOdZV4&encryption=none#Proxy-XHTTP")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, skip := surgeSkipMsg(n); skip {
		t.Fatal("official XHTTP+REALITY example must not be degraded")
	}
	got := renderSurgeNode(n)
	mustContain(t, got,
		"Proxy-XHTTP = vless,1.2.3.4,443",
		"username=2cae91b3-f85c-433b-88ee-a002b9ed6d61",
		"xhttp=true", "xhttp-path=/xhttp", "sni=www.microsoft.com",
		"reality-public-key=dwrjY6KiAMPxKdlF7T4AWFXXBtsxeHCXtBQYeCOdZV4")
	// REALITY implies TLS; tls=true / skip-cert-verify must not be emitted.
	mustNotContain(t, got, "tls=true", "ws=", "grpc", "skip-cert-verify", "encryption=")
}

func TestStrict_SurgeVLESS_XHTTPTLSCDN(t *testing.T) {
	// Official example "Proxy-XHTTP-CDN": XHTTP + TLS through a CDN.
	n, err := parseShareURI("vless://2cae91b3-f85c-433b-88ee-a002b9ed6d61@cdn.example.com:443" +
		"?type=xhttp&path=/xhttp&security=tls&encryption=none#Proxy-XHTTP-CDN")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, skip := surgeSkipMsg(n); skip {
		t.Fatal("official XHTTP+TLS example must not be degraded")
	}
	got := renderSurgeNode(n)
	mustContain(t, got, "Proxy-XHTTP-CDN = vless,cdn.example.com,443",
		"xhttp=true", "xhttp-path=/xhttp", "tls=true")
	mustNotContain(t, got, "reality", "ws=", "grpc", "encryption=")
}

func TestStrict_SurgeVLESS_VLESSEncryptionVision(t *testing.T) {
	// Official example "Proxy-Enc": RAW + VLESS Encryption + Vision, no TLS.
	// The manual: "Vision requires TLS 1.3 ... and the RAW transport. With
	// VLESS Encryption, Vision runs on the encryption layer instead: it needs
	// no TLS".
	n, err := parseShareURI("vless://2cae91b3-f85c-433b-88ee-a002b9ed6d61@1.2.3.4:443" +
		"?flow=xtls-rprx-vision&encryption=mlkem768x25519plus.native.0rtt.vbS7cJA...Lc9lQ#Proxy-Enc")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, skip := surgeSkipMsg(n); skip {
		t.Fatal("official VLESS Encryption + Vision example must not be degraded")
	}
	got := renderSurgeNode(n)
	mustContain(t, got, "Proxy-Enc = vless,1.2.3.4,443",
		"flow=xtls-rprx-vision",
		"encryption=mlkem768x25519plus.native.0rtt.vbS7cJA...Lc9lQ")
	mustNotContain(t, got, "tls=true", "reality", "ws=", "grpc")
}

func TestStrict_SurgeVLESS_WSEncryptionVision(t *testing.T) {
	// Matrix row: WebSocket / "With VLESS Encryption" for Vision flow.
	n, err := parseShareURI("vless://u@ws.example.com:443" +
		"?type=ws&path=/v&flow=xtls-rprx-vision" +
		"&encryption=mlkem768x25519plus.native.1rtt.KEY&security=tls#wse")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, skip := surgeSkipMsg(n); skip {
		t.Fatal("WS + VLESS Encryption + Vision is a documented combination")
	}
	got := renderSurgeNode(n)
	mustContain(t, got, "ws=true", "ws-path=/v", "flow=xtls-rprx-vision",
		"encryption=mlkem768x25519plus.native.1rtt.KEY", "tls=true")
}

func TestStrict_SurgeVLESS_XHTTPModes(t *testing.T) {
	// "xhttp-mode: Optional, auto, packet-up, stream-up or stream-one".
	for _, mode := range []string{"auto", "packet-up", "stream-up", "stream-one"} {
		n, _ := parseShareURI("vless://u@x.example.com:443" +
			"?type=xhttp&path=/x&mode=" + mode + "&security=tls&encryption=none#m")
		if _, skip := surgeSkipMsg(n); skip {
			t.Fatalf("xhttp-mode=%s must be accepted", mode)
		}
		got := renderSurgeNode(n)
		mustContain(t, got, "xhttp=true", "xhttp-mode="+mode)
	}
	bad, _ := parseShareURI("vless://u@x.example.com:443" +
		"?type=xhttp&path=/x&mode=bogus&security=tls&encryption=none#bad")
	if reason, skip := surgeSkipMsg(bad); !skip || !strings.Contains(reason, "xhttp-mode") {
		t.Fatalf("xhttp-mode=bogus must degrade: skip=%v reason=%q", skip, reason)
	}
	if got := renderSurgeNode(bad); got != "" {
		t.Fatalf("degraded xhttp mode must render empty: %s", got)
	}
}

func TestStrict_SurgeVLESS_SplithttpAlias(t *testing.T) {
	// Share-link table: "type=xhttp (or splithttp), path, host, mode".
	n, _ := parseShareURI("vless://u@x.example.com:443" +
		"?type=splithttp&path=/x&host=cdn.example.com&mode=packet-up&security=tls&encryption=none#sh")
	if _, skip := surgeSkipMsg(n); skip {
		t.Fatal("splithttp alias must be accepted")
	}
	got := renderSurgeNode(n)
	mustContain(t, got, "xhttp=true", "xhttp-path=/x",
		"xhttp-host=cdn.example.com", "xhttp-mode=packet-up")
	mustNotContain(t, got, "ws=", "grpc")
}

// ---- Surge VLESS: closed sets and the official 4-row matrix ---------------

func TestStrict_SurgeVLESS_ClosedSetDegradation(t *testing.T) {
	cases := []struct {
		name string
		uri  string
		want string
	}{
		{"flow-out-of-set", "vless://u@h:443?flow=xtls-rprx-direct&encryption=none#f", "flow"},
		{"sid-non-hex", "vless://u@h:443?security=reality&pbk=PK&sid=zzzz&encryption=none#s", "十六进制"},
		{"sid-too-long", "vless://u@h:443?security=reality&pbk=PK&sid=0123456789abcdef0&encryption=none#s2", "十六进制"},
		{"grpc-mode-out-of-set", "vless://u@h:443?type=grpc&serviceName=gs&mode=bogus&security=tls&encryption=none#gm", "grpc-mode"},
		{"xhttp-mode-out-of-set", "vless://u@h:443?type=xhttp&path=/x&mode=bogus&security=tls&encryption=none#xm", "xhttp-mode"},
		{"ws-path-no-slash", "vless://u@h:443?type=ws&path=no-slash&security=tls&encryption=none#wp", "ws-path"},
		{"encryption-bad-shape", "vless://u@h:443?security=tls&encryption=garbage#eb", "mlkem768x25519plus"},
		{"grpc-never-vision", "vless://u@h:443?type=grpc&serviceName=gs&flow=xtls-rprx-vision&encryption=mlkem768x25519plus.native.1rtt.KEY&security=tls#gv", "gRPC"},
		{"ws-vision-needs-encryption", "vless://u@h:443?type=ws&path=/v&flow=xtls-rprx-vision&security=tls&encryption=none#wv", "WebSocket"},
		{"xhttp-vision-needs-encryption", "vless://u@h:443?type=xhttp&path=/x&flow=xtls-rprx-vision&security=tls&encryption=none#xv", "XHTTP"},
		{"raw-vision-needs-security", "vless://u@h:443?flow=xtls-rprx-vision&encryption=none#rv", "Vision"},
		{"httpupgrade", "vless://u@h:443?type=httpupgrade&security=tls&encryption=none#hu", "传输"},
		{"mkcp", "vless://u@h:443?type=mkcp&security=tls&encryption=none#mk", "传输"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, err := parseShareURI(c.uri)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			reason, skip := surgeSkipMsg(n)
			if !skip {
				t.Fatalf("expected degradation, got rendered line: %s", renderSurgeNode(n))
			}
			if !strings.Contains(reason, c.want) {
				t.Fatalf("reason %q lacks %q", reason, c.want)
			}
			if got := renderSurgeNode(n); got != "" {
				t.Fatalf("degraded node must render empty: %s", got)
			}
		})
	}
}

// ---- Surge: other protocols' documented closed sets -----------------------

func TestStrict_SurgeSS_ClosedSets(t *testing.T) {
	base := func(method string, plugin string) *shareNode {
		return &shareNode{Name: "ss", Protocol: "ss", Host: "h", Port: "443",
			Password: "pw", Method: method, Params: map[string]string{"plugin": plugin}}
	}
	// Surge's list includes `none`; Loon's does not.
	for _, m := range []string{"aes-128-gcm", "2022-blake3-aes-256-gcm", "none"} {
		if _, skip := surgeSkipMsg(base(m, "")); skip {
			t.Fatalf("Surge SS method %q is documented and must render", m)
		}
	}
	// Loon has bf-cfb / camellia-* / idea-cfb that Surge does NOT document.
	for _, m := range []string{"bf-cfb", "camellia-128-cfb", "idea-cfb", "bogus"} {
		if reason, skip := surgeSkipMsg(base(m, "")); !skip || !strings.Contains(reason, "加密方式") {
			t.Fatalf("Surge SS method %q must degrade: skip=%v reason=%q", m, skip, reason)
		}
	}
	// "obfs-uri: Only meaningful with obfs=http."
	gotTLS := renderSurgeNode(base("aes-128-gcm", "obfs-local;obfs=tls;obfs-uri=/x"))
	mustContain(t, gotTLS, "obfs=tls")
	mustNotContain(t, gotTLS, "obfs-uri")
	gotHTTP := renderSurgeNode(base("aes-128-gcm", "obfs-local;obfs=http;obfs-uri=/x"))
	mustContain(t, gotHTTP, "obfs=http", "obfs-uri=/x")
	if _, skip := surgeSkipMsg(base("aes-128-gcm", "obfs-local;obfs=bogus")); !skip {
		t.Fatal("Surge SS obfs=bogus must degrade")
	}
}

func TestStrict_SurgeAnyTLS_Transport(t *testing.T) {
	// policies/anytls.html documents only password and reuse - no transport.
	ws, _ := parseShareURI("anytls://pw@h:443?type=ws&security=tls#a")
	if reason, skip := surgeSkipMsg(ws); !skip || !strings.Contains(reason, "TCP") {
		t.Fatalf("Surge anytls over ws must degrade: skip=%v reason=%q", skip, reason)
	}
	if got := renderSurgeNode(ws); got != "" {
		t.Fatalf("degraded anytls must render empty: %s", got)
	}
	// A plain anytls link still renders with the shared TLS parameters.
	plain, _ := parseShareURI("anytls://pw@h:443?alpn=h3#a")
	mustContain(t, renderSurgeNode(plain), "anytls,h,443", "password=pw", "alpn=h3")
}

// ---- Loon: documented closed sets -----------------------------------------

func TestStrict_LoonSS_Methods(t *testing.T) {
	base := func(method string) *shareNode {
		return &shareNode{Name: "ss", Protocol: "ss", Host: "h", Port: "443",
			Password: "pw", Method: method, Params: map[string]string{}}
	}
	// Verbatim from docs/Node "支持的加密方式".
	for _, m := range []string{"aes-128-gcm", "bf-cfb", "idea-cfb", "salsa20"} {
		got := renderLoonNode(base(m))
		mustContain(t, got, "Shadowsocks,h,443,"+m+",\"pw\"")
	}
	// Loon's list has NO `none` (Surge's does) - a useful cross-check.
	for _, m := range []string{"none", "bogus"} {
		if reason, skip := loonSkipMsg(base(m)); !skip || !strings.Contains(reason, "加密方式") {
			t.Fatalf("Loon SS method %q must degrade: skip=%v reason=%q", m, skip, reason)
		}
		if got := renderLoonNode(base(m)); got != "" {
			t.Fatalf("degraded Loon SS must render empty: %s", got)
		}
	}
}

func TestStrict_LoonVMess_Ciphers(t *testing.T) {
	base := func(method string) *shareNode {
		return &shareNode{Name: "v", Protocol: "vmess", Host: "h", Port: "443",
			Password: "uuid", Method: method, Params: map[string]string{}}
	}
	// docs/Node: none, auto, aes-128-cfb, aes-128-gcm, chacha20-ietf-poly1305.
	for _, m := range []string{"none", "auto", "aes-128-cfb", "chacha20-ietf-poly1305"} {
		mustContain(t, renderLoonNode(base(m)), "VMess,h,443,"+m+",\"uuid\"")
	}
	for _, m := range []string{"aes-256-gcm", "bogus"} {
		if got := renderLoonNode(base(m)); got != "" {
			t.Fatalf("Loon VMess cipher %q must degrade: %s", m, got)
		}
	}
}

func TestStrict_LoonVLESS_Flows(t *testing.T) {
	base := func(flow string) *shareNode {
		return &shareNode{Name: "v", Protocol: "vless", Host: "h", Port: "443",
			Password: "uuid", Params: map[string]string{"flow": flow}}
	}
	// docs/Node VLESS: "`flow` 当前支持 `xtls-rprx-vision`" only.
	mustContain(t, renderLoonNode(base("xtls-rprx-vision")), "flow=xtls-rprx-vision")
	if reason, skip := loonSkipMsg(base("xtls-rprx-vision-udp443")); !skip || !strings.Contains(reason, "flow") {
		t.Fatalf("Loon VLESS udp443 flow must degrade: skip=%v reason=%q", skip, reason)
	}
	if got := renderLoonNode(base("xtls-rprx-vision-udp443")); got != "" {
		t.Fatalf("degraded Loon VLESS must render empty: %s", got)
	}
	// Surge documents BOTH flow values - the sets really are client-specific.
	n := &shareNode{Name: "v", Protocol: "vless", Host: "h", Port: "443",
		Password: "uuid", Params: map[string]string{
			"flow": "xtls-rprx-vision-udp443", "security": "reality", "pbk": "PK", "encryption": "none"}}
	mustContain(t, renderSurgeNode(n), "flow=xtls-rprx-vision-udp443")
}

func TestStrict_LoonHysteria2_Obfs(t *testing.T) {
	base := func(obfs string) *shareNode {
		return &shareNode{Name: "h", Protocol: "hysteria2", Host: "h", Port: "443",
			Password: "pw", Params: map[string]string{"obfs": obfs, "obfs-password": "opw"}}
	}
	// docs/Node Hysteria 2 has a Gecko section and documents BOTH
	// salamander-password and gecko-password, mutually exclusive.
	mustContain(t, renderLoonNode(base("salamander")), "salamander-password=opw")
	gecko := base("gecko")
	if _, skip := loonSkipMsg(gecko); skip {
		t.Fatal("docs/Node documents Gecko; it must not degrade")
	}
	mustContain(t, renderLoonNode(gecko), "gecko-password=opw")
	mustNotContain(t, renderLoonNode(gecko), "salamander-password")
	// An obfs value outside the documented set still degrades.
	bogus := base("bogus")
	if reason, skip := loonSkipMsg(bogus); !skip || !strings.Contains(reason, "混淆") {
		t.Fatalf("Loon Hysteria2 bogus obfs must degrade: skip=%v reason=%q", skip, reason)
	}
	// Surge documents both, and they are mutually exclusive.
	mustContain(t, renderSurgeNode(base("gecko")), "gecko-password=opw")
	// Mihomo Alpha webrtc is not in the Surge or Loon manuals.
	webrtc := base("webrtc")
	if reason, skip := loonSkipMsg(webrtc); !skip || !strings.Contains(reason, "混淆") {
		t.Fatalf("Loon must skip webrtc obfs: skip=%v reason=%q", skip, reason)
	}
	if reason, skip := surgeSkipMsg(webrtc); !skip || !strings.Contains(reason, "salamander") {
		t.Fatalf("Surge must skip webrtc obfs: skip=%v reason=%q", skip, reason)
	}
	if got := renderLoonNode(webrtc); got != "" {
		t.Fatalf("Loon webrtc node must render empty, got %q", got)
	}
	if got := renderSurgeNode(webrtc); got != "" {
		t.Fatalf("Surge webrtc node must render empty, got %q", got)
	}
}

// ---- Loon: official declaration forms and kept empirical behaviour --------

func TestStrict_Loon_OfficialQuotingForms(t *testing.T) {
	// Every Format line in docs/Node writes the positional credential in
	// double quotes: Shadowsocks,...,"password" / VMess,...,"UUID" /
	// VLESS,...,"UUID" / Trojan,...,"password" / Hysteria2,...,"password" /
	// AnyTLS,...,"password".
	nodes := []*shareNode{
		{Name: "a", Protocol: "ss", Host: "h", Port: "443", Password: "pw", Method: "aes-128-gcm", Params: map[string]string{}},
		{Name: "b", Protocol: "vmess", Host: "h", Port: "443", Password: "uuid", Method: "auto", Params: map[string]string{}},
		{Name: "c", Protocol: "vless", Host: "h", Port: "443", Password: "uuid", Params: map[string]string{}},
		{Name: "d", Protocol: "trojan", Host: "h", Port: "443", Password: "pw", Params: map[string]string{}},
		{Name: "e", Protocol: "hysteria2", Host: "h", Port: "443", Password: "pw", Params: map[string]string{}},
		{Name: "f", Protocol: "anytls", Host: "h", Port: "443", Password: "pw", Params: map[string]string{}},
	}
	wants := []string{
		`Shadowsocks,h,443,aes-128-gcm,"pw"`,
		`VMess,h,443,auto,"uuid"`,
		`VLESS,h,443,"uuid"`,
		`Trojan,h,443,"pw"`,
		`Hysteria2,h,443,"pw"`,
		`AnyTLS,h,443,"pw"`,
	}
	for i, n := range nodes {
		mustContain(t, renderLoonNode(n), wants[i])
	}
}

func TestStrict_Loon_KeptEmpiricalBehaviours(t *testing.T) {
	// Two documented-vs-measured deviations that the user explicitly chose
	// to KEEP. They are asserted here so a future "alignment" cannot silently
	// drop them, and they must be disclosed in the evidence report.

	// 0) AnyTLS REALITY is NOT a deviation: docs/Node documents
	//    public-key / short-id for AnyTLS REALITY, so the renderer emits them
	//    (see TestRenderLoonAnyTLSReality).
	at, _ := parseShareURI("anytls://pw@h:443?security=reality&pbk=PK&sid=abcd&sni=www.microsoft.com#ar")
	mustContain(t, renderLoonNode(at), `AnyTLS,h,443,"pw"`, "sni=www.microsoft.com", `public-key="PK"`, "short-id=abcd")
	mustNotContain(t, renderLoonNode(at), "over-tls")

	// 1) docs/Node uses server-ports for port hopping only, but Loon's Hysteria 2
	//    plugin does not dial a single-port node without the field.
	hy, _ := parseShareURI("hy2://pw@h:13290#hy")
	mustContain(t, renderLoonNode(hy), `server-ports="13290"`)

	// 2) The official Trojan REALITY example has NO over-tls=true, while
	//    VMess/VLESS REALITY examples do. The exporter emits it uniformly.
	tr, _ := parseShareURI("trojan://pw@h:443?security=reality&pbk=PK&sid=abcd&sni=www.example.com#tr")
	mustContain(t, renderLoonNode(tr), "over-tls=true", `public-key="PK"`)
}

// ---- Loon / Surge: protocols with no policy line -------------------------

func TestStrict_LoonSurgeUnsupportedProtocolsAreNamed(t *testing.T) {
	// docs/Node and manual.nssurge.com/policies document no ShadowQUIC,
	// Sudoku or TrustTunnel policy. The node must degrade to a named skip
	// comment (not "unparsable share link") so users can see why it vanished.
	cases := []struct {
		uri, proto, loon, surge string
	}{
		{"shadowquic://alice:pw@h:443?sni=www.microsoft.com#sq", "shadowquic", "Loon 暂不支持 ShadowQUIC 协议", "Surge 暂不支持 ShadowQUIC 协议"},
		{"sudoku://h:443?key=abc#sd", "sudoku", "Loon 暂不支持 Sudoku 协议", "Surge 暂不支持 Sudoku 协议"},
		{"trusttunnel://u:p@h:443?sni=x#tt", "trusttunnel", "Loon 暂不支持 TrustTunnel 协议", "Surge 暂不支持 TrustTunnel 协议"},
	}
	for _, c := range cases {
		n, err := parseShareURI(c.uri)
		if err != nil {
			t.Fatalf("%s: parseShareURI: %v", c.uri, err)
		}
		if n.Protocol != c.proto {
			t.Fatalf("%s: protocol = %q, want %q", c.uri, n.Protocol, c.proto)
		}
		if reason, skip := loonSkipMsg(n); !skip || reason != c.loon {
			t.Fatalf("%s: loon skip = %v %q, want %q", c.uri, skip, reason, c.loon)
		}
		if got := renderLoonNode(n); got != "" {
			t.Fatalf("%s: loon must not render, got %q", c.uri, got)
		}
		if reason, skip := surgeSkipMsg(n); !skip || reason != c.surge {
			t.Fatalf("%s: surge skip = %v %q, want %q", c.uri, skip, reason, c.surge)
		}
		if got := renderSurgeNode(n); got != "" {
			t.Fatalf("%s: surge must not render, got %q", c.uri, got)
		}
	}
}

// ---- Loon XHTTP: official docs/Node XHTTP examples (verbatim fields) -------
//
// nsloon.app/docs/Node and /en/docs/Node declare XHTTP a transport for VLESS,
// VMess and Trojan. Every parameter name/value asserted below is transcribed
// from those pages; no undocumented field is emitted.

func TestStrict_LoonVLESS_XHTTPOfficialExample(t *testing.T) {
	// Official: VLESS-XHTTP = VLESS,vless.example.com,443,"uuid",
	//   transport=xhttp,path=/xhttp,host=vless.example.com,over-tls=true,
	//   sni=vless.example.com,alpn=h2,xhttp-mode=packet-up,udp=true
	n, err := parseShareURI("vless://52396e06-041a-4cc2-be5c-8525eb457809@vless.example.com:443" +
		"?type=xhttp&path=/xhttp&host=vless.example.com&security=tls&sni=vless.example.com" +
		"&alpn=h2&mode=packet-up#VLESS-XHTTP")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, skip := loonSkipMsg(n); skip {
		t.Fatal("official VLESS XHTTP example must not degrade")
	}
	got := renderLoonNode(n)
	mustContain(t, got,
		`VLESS-XHTTP = VLESS,vless.example.com,443,"52396e06-041a-4cc2-be5c-8525eb457809"`,
		"transport=xhttp", "path=/xhttp", "host=vless.example.com",
		"over-tls=true", "sni=vless.example.com", "alpn=h2",
		"xhttp-mode=packet-up", "udp=true")
	// "VLESS nodes omit flow" under XHTTP, and Loon has no encryption field.
	mustNotContain(t, got, "flow=", "encryption=")
}

func TestStrict_LoonVLESS_XHTTPOmitsFlow(t *testing.T) {
	// Even if a share link carries flow, the XHTTP example omits it.
	n, _ := parseShareURI("vless://u@v.example.com:443?type=xhttp&path=/x" +
		"&flow=xtls-rprx-vision&security=tls&mode=auto#x")
	got := renderLoonNode(n)
	mustContain(t, got, "transport=xhttp", "xhttp-mode=auto")
	mustNotContain(t, got, "flow=")
}

func TestStrict_LoonVMess_XHTTPOfficialExample(t *testing.T) {
	// Official: VMess-XHTTP = VMess,...,aes-128-gcm,"uuid",alterId=0,
	//   transport=xhttp,path=/xhttp,host=...,alpn=http/1.1,xhttp-mode=stream-up
	n := &shareNode{
		Name: "VMess-XHTTP", Protocol: "vmess", Host: "vmess.example.com",
		Port: "443", Password: "52396e06-041a-4cc2-be5c-8525eb457809",
		Method: "aes-128-gcm",
		Params: map[string]string{
			"type": "xhttp", "path": "/xhttp", "host": "vmess.example.com",
			"security": "tls", "sni": "vmess.example.com", "alpn": "http/1.1", "mode": "stream-up",
		},
	}
	if _, skip := loonSkipMsg(n); skip {
		t.Fatal("official VMess XHTTP example must not degrade")
	}
	got := renderLoonNode(n)
	mustContain(t, got,
		`VMess-XHTTP = VMess,vmess.example.com,443,aes-128-gcm,"52396e06-041a-4cc2-be5c-8525eb457809"`,
		"alterId=0", "transport=xhttp", "path=/xhttp", "host=vmess.example.com",
		"alpn=http/1.1", "xhttp-mode=stream-up", "over-tls=true")
}

func TestStrict_LoonTrojan_XHTTPOfficialExample(t *testing.T) {
	// Official: Trojan-XHTTP = Trojan,...,"password",transport=xhttp,
	//   path=/xhttp,host=...,alpn=h2,xhttp-mode=stream-one,udp=true
	n, err := parseShareURI("trojan://password@trojan.example.com:443" +
		"?type=xhttp&path=/xhttp&host=trojan.example.com&sni=trojan.example.com" +
		"&alpn=h2&mode=stream-one#Trojan-XHTTP")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, skip := loonSkipMsg(n); skip {
		t.Fatal("official Trojan XHTTP example must not degrade")
	}
	got := renderLoonNode(n)
	mustContain(t, got,
		`Trojan-XHTTP = Trojan,trojan.example.com,443,"password"`,
		"transport=xhttp", "path=/xhttp", "host=trojan.example.com",
		"sni=trojan.example.com", "alpn=h2", "xhttp-mode=stream-one", "udp=true")
}

func TestStrict_LoonXHTTPModesClosedSet(t *testing.T) {
	// docs/Node: auto, packet-up, stream-up, stream-one. An out-of-set mode
	// degrades the whole line; it must not silently fall back to auto.
	for _, mode := range []string{"auto", "packet-up", "stream-up", "stream-one"} {
		n, _ := parseShareURI("vless://u@h:443?type=xhttp&path=/x&mode=" + mode + "#m")
		if reason, skip := loonSkipMsg(n); skip {
			t.Fatalf("xhttp-mode=%s must be accepted: %s", mode, reason)
		}
		mustContain(t, renderLoonNode(n), "xhttp-mode="+mode)
	}
	bad, _ := parseShareURI("vless://u@h:443?type=xhttp&path=/x&mode=bogus#m")
	if reason, skip := loonSkipMsg(bad); !skip || !strings.Contains(reason, "xhttp-mode") {
		t.Fatalf("xhttp-mode=bogus must degrade: skip=%v reason=%q", skip, reason)
	}
	if got := renderLoonNode(bad); got != "" {
		t.Fatalf("degraded xhttp node must render empty: %s", got)
	}
}
