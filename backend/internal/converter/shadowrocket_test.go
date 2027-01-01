package converter

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func decodeB64Sub(t *testing.T, raw []byte) []string {
	t.Helper()
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("subscription is not valid std base64: %v\nbody=%q", err, raw)
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(string(dec)), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

func TestShadowrocketSubscriptionFromLinksFiltersAndNormalizes(t *testing.T) {
	links := []string{
		"vless://11111111-1111-1111-1111-111111111111@example.com:443?type=tcp&security=reality&pbk=pubkey&sid=01&sni=www.example.com#%E9%A6%99%E6%B8%AF%20Reality",
		"trojan://secret@hk2.example.com:443?security=tls&sni=hk2.example.com#%E9%A6%99%E6%B8%AF%20Reality",
		"hysteria2://pass123@hy2.example.com:8443?down=100+Mbps&up=20.5%20Mbps&sni=hy2.example.com&insecure=1#HY2",
		"shadowquic://user:pw@sq.example.com:443?sni=sq.example.com#SQ",
		"tuic://tokenonly123@tuic4.example.com:443?alpn=h3#TUIC4",
		"tuic://11111111-1111-1111-1111-111111111111:pass%40word@tuic5.example.com:443?congestion_control=bbr&sni=example.com#TUIC5",
	}
	raw, skipped, err := shadowrocketSubscriptionFromLinks(links)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skipped != 2 {
		t.Fatalf("skipped = %d, want 2", skipped)
	}
	got := decodeB64Sub(t, raw)
	if len(got) != 4 {
		t.Fatalf("want 4 kept links, got %d:\n%s", len(got), strings.Join(got, "\n"))
	}
	joined := strings.Join(got, "\n")
	if strings.Contains(joined, "shadowquic://") || strings.Contains(joined, "tokenonly123") {
		t.Fatalf("unsupported node leaked into subscription:\n%s", joined)
	}
	// Userinfo credential escaping must survive untouched.
	if !strings.Contains(got[3], "tuic://11111111-1111-1111-1111-111111111111:pass%40word@") {
		t.Fatalf("tuic v5 userinfo was rewritten: %s", got[3])
	}
	// Duplicate display names become deterministic name / name-2.
	if !strings.HasSuffix(got[0], "#"+urlEncodeFragment("香港 Reality")) {
		t.Fatalf("first fragment = %s", got[0])
	}
	if !strings.HasSuffix(got[1], "#"+urlEncodeFragment("香港 Reality-2")) {
		t.Fatalf("second fragment = %s", got[1])
	}
	// HY2 bandwidth normalized to plain Mbps numbers and allowInsecure mirrored.
	hy2 := got[2]
	for _, want := range []string{"down=100", "downmbps=100", "up=20.5", "upmbps=20.5", "allowInsecure=1"} {
		if !strings.Contains(hy2, want) {
			t.Fatalf("hy2 link missing %q: %s", want, hy2)
		}
	}
}

func urlEncodeFragment(s string) string {
	return url.PathEscape(s)
}

func TestShadowrocketSubscriptionOnlyUnsupportedReturnsError(t *testing.T) {
	_, skipped, err := shadowrocketSubscriptionFromLinks([]string{
		"shadowquic://user:pw@sq.example.com:443#SQ",
		"tuic://tokenonly@tuic4.example.com:443#TUIC4",
	})
	if err == nil || !strings.Contains(err.Error(), "no Shadowrocket-compatible share links") {
		t.Fatalf("want unsupported-links error, got %v", err)
	}
	if skipped != 2 {
		t.Fatalf("skipped = %d, want 2", skipped)
	}

	if _, _, err := shadowrocketSubscriptionFromLinks(nil); err == nil {
		t.Fatalf("empty input must return an error")
	}
}

func TestGenerateUserAndAccessTokenShadowrocketSubscription(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{}, &models.Listener{}, &models.ListenerUser{},
		&models.ProxyUser{}, &models.AccessToken{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	listener := models.Listener{
		Name: "sr-vless", Protocol: "vless", BindAddress: "0.0.0.0", Port: "10443",
		Enabled: true, PublicHost: "sr.example.com",
		Config: `{"users":[{"username":"alice","uuid":"11111111-1111-1111-1111-111111111111"}]}`,
	}
	if err := db.Create(&listener).Error; err != nil {
		t.Fatalf("create listener: %v", err)
	}
	pu := models.ProxyUser{
		Username: "alice", UUID: "11111111-1111-1111-1111-111111111111",
		SubToken: "sr-token-1", Enabled: true,
	}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatalf("create proxy user: %v", err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: listener.ID, ProxyUserID: pu.ID}).Error; err != nil {
		t.Fatalf("bind listener: %v", err)
	}

	gen := func(l models.Listener, host string, creds []user.Credential) ([]string, error) {
		return []string{
			"vless://11111111-1111-1111-1111-111111111111@" + host + ":" + l.Port + "?type=tcp&security=tls#NodeA",
			"shadowquic://u:p@sq.example.com:1#SQ",
		}, nil
	}
	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/sub/sr-token-1?target=shadowrocket", nil)
	req.Host = "panel.example.com"

	raw, err := GenerateUserShadowrocketSubscription(db, pu, req, gen)
	if err != nil {
		t.Fatalf("user shadowrocket subscription: %v", err)
	}
	lines := decodeB64Sub(t, raw)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "vless://") {
		t.Fatalf("unexpected user shadowrocket lines: %v", lines)
	}

	tok := models.AccessToken{Name: "node", Token: "acc-tok-sr", Enabled: true, ListenerID: listener.ID}
	rawTok, err := GenerateAccessTokenShadowrocketSubscription(db, tok, req, gen)
	if err != nil {
		t.Fatalf("access token shadowrocket subscription: %v", err)
	}
	linesTok := decodeB64Sub(t, rawTok)
	if len(linesTok) != 1 || !strings.HasPrefix(linesTok[0], "vless://") {
		t.Fatalf("unexpected access token shadowrocket lines: %v", linesTok)
	}

	// Disabled users must be refused like other subscription formats.
	pu.Enabled = false
	if _, err := GenerateUserShadowrocketSubscription(db, pu, req, gen); err == nil {
		t.Fatalf("disabled user must not export a Shadowrocket subscription")
	}
}

func TestShadowrocketSubscriptionNaiveSchemesFiltered(t *testing.T) {
	links := []string{
		"naive+https://alice:secret@naive.example.com:443#Naive-1",
		"naive+quic://alice:secret@naive.example.com:443#Naive-2",
		"sudoku://sudoku.example.com:443?key=abc#Sudoku-1",
		"trusttunnel://pw@tt.example.com:443#TrustTunnel-1",
		"vless://11111111-1111-1111-1111-111111111111@vless.example.com:443?type=tcp&security=tls#VLESS-1",
	}
	raw, skipped, err := shadowrocketSubscriptionFromLinks(links)
	if err != nil {
		t.Fatalf("unexpected error for mixed links: %v", err)
	}
	if skipped != 4 {
		t.Fatalf("skipped = %d, want 4 (two naive+ URIs, sudoku, and trusttunnel)", skipped)
	}
	got := decodeB64Sub(t, raw)
	if len(got) != 1 {
		t.Fatalf("kept links = %v, want exactly 1", got)
	}
	body := got[0]
	if strings.Contains(body, "naive") || strings.Contains(body, "sudoku") || strings.Contains(body, "trusttunnel") {
		t.Fatalf("unsupported share URI leaked into Shadowrocket output:\n%s", body)
	}
	if !strings.HasPrefix(body, "vless://11111111-1111-1111-1111-111111111111@vless.example.com:443") {
		t.Fatalf("vless link missing from Shadowrocket output:\n%s", body)
	}

	// When only Naive-style URIs are supplied, report a clear unsupported error
	// rather than emitting an empty subscription.
	_, _, err = shadowrocketSubscriptionFromLinks([]string{
		"naive+https://alice:secret@naive.example.com:443#Naive-1",
	})
	if err == nil || !strings.Contains(err.Error(), "no Shadowrocket-compatible share links") {
		t.Fatalf("expected unsupported-links error for Naive-only URIs, got %v", err)
	}
}

func TestShadowrocketVMessNamesAndTLS(t *testing.T) {
	vmess := "vmess://" + EncodeBase64([]byte(`{"ps":"香港","add":"hk.example","id":"client","port":443,"net":"ws","path":"/socket","tls":"tls","allowInsecure":"1","extra":{"value":2}}`))
	raw, skipped, err := shadowrocketSubscriptionFromLinks([]string{
		"vless://id@one.example:443#香港",
		"trojan://pw@two.example:443#香港-2",
		vmess, vmess,
		"trojan://pw@three.example:443#香港",
	})
	if err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	lines := decodeB64Sub(t, raw)
	if len(lines) != 5 || !strings.HasSuffix(lines[4], "#"+url.PathEscape("香港-5")) {
		t.Fatalf("unexpected names: %v", lines)
	}
	for i, want := range []string{"香港-3", "香港-4"} {
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(lines[i+2], "vmess://"))
		if err != nil {
			t.Fatal(err)
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(b, &obj); err != nil {
			t.Fatal(err)
		}
		if string(obj["ps"]) != `"`+want+`"` || string(obj["skip-cert-verify"]) != "true" ||
			string(obj["port"]) != "443" || string(obj["path"]) != `"/socket"` || string(obj["extra"]) != `{"value":2}` {
			t.Fatalf("unexpected VMess fields: %s", b)
		}
	}
}

func TestShadowrocketNativeProtocols(t *testing.T) {
	secret := "key+/@?="
	server := "[2001:db8::1]:443"
	credential := "chacha20-ietf-poly1305:" + secret
	snell := "snell://" + server + "?psk=" + url.QueryEscape(secret)
	links := []string{
		snell + "&version=6&mode=unshaped&udp=1#V6",
		snell + "&version=5&obfs=tls&obfs-host=cdn.example#V5",
		"tuic://uuid:p%40ss@" + server + "?congestion_control=cubic&allow_insecure=1#TUIC",
		"ss://" + EncodeBase64([]byte(credential)) + "@" + server + "?plugin=obfs-local%3Bobfs%3Dtls#SS",
	}
	raw, skipped, err := shadowrocketSubscriptionFromLinks(links)
	if err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	lines := decodeB64Sub(t, raw)
	if len(lines) != len(links) {
		t.Fatalf("got %d links, want %d", len(lines), len(links))
	}
	payload, query, _ := strings.Cut(strings.TrimPrefix(lines[0], "snell://"), "?")
	endpoint, err := base64.RawStdEncoding.DecodeString(payload)
	if err != nil || string(endpoint) != credential+"@"+server || query != "mode=unshaped&udp=1&version=6#V6" {
		t.Fatalf("invalid Snell endpoint: %s", lines[0])
	}
	for index, plugin := range map[int]string{1: "obfs-local;obfs=tls;obfs-host=cdn.example", 3: "obfs-local;obfs=tls"} {
		u, err := url.Parse(lines[index])
		if err != nil || u.Host != server || u.User == nil || u.Query().Get("plugin") != plugin || u.Query().Has("psk") {
			t.Fatalf("invalid plugin URI: %s", lines[index])
		}
		decoded, err := base64.RawURLEncoding.DecodeString(u.User.Username())
		if err != nil || string(decoded) != credential {
			t.Fatalf("invalid plugin credentials: %s", lines[index])
		}
	}
	tuic, err := url.Parse(lines[2])
	if err != nil || tuic.User.String() != "uuid:p%40ss" || tuic.Query().Get("congestion_controller") != "cubic" ||
		tuic.Query().Get("allowInsecure") != "1" {
		t.Fatalf("invalid TUIC URI: %s", lines[2])
	}
}

func TestShadowrocketAccessTokenStopsOnCredentialFailure(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// Omit listener_users to force the credentials lookup to fail.
	if err := db.AutoMigrate(&models.Listener{}); err != nil {
		t.Fatal(err)
	}
	l := models.Listener{Name: "node", Protocol: "vless", Enabled: true, Port: "443"}
	if err := db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	gen := func(models.Listener, string, []user.Credential) ([]string, error) {
		t.Fatal("must not fall back to listener defaults on a credential lookup error")
		return nil, nil
	}
	if _, err := GenerateAccessTokenShadowrocketSubscription(db, models.AccessToken{ListenerID: l.ID}, nil, gen); err == nil {
		t.Fatal("expected a credentials error")
	}
}

func TestShadowrocketVMessRealityConvertedToXrayQueryURI(t *testing.T) {
	// 3m-ui's VMessCompiler emits v2rayN JSON with tls="reality", pbk, sid.
	// Shadowrocket export must rewrite it to Xray query URI (Sub-Store uri.js @ 4e08f54f).
	vmessReality := "vmess://" + EncodeBase64([]byte(`{"v":"2","ps":"VMess Reality","add":"vm.example.com","port":"443","id":"11111111-1111-1111-1111-111111111111","aid":"0","scy":"auto","net":"tcp","type":"none","tls":"reality","pbk":"PUBKEY123","sid":"abcd","sni":"www.microsoft.com","fp":"chrome"}`))
	raw, skipped, err := shadowrocketSubscriptionFromLinks([]string{vmessReality})
	if err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	lines := decodeB64Sub(t, raw)
	if len(lines) != 1 {
		t.Fatalf("want 1 line, got %v", lines)
	}
	u, err := url.Parse(lines[0])
	if err != nil {
		t.Fatalf("invalid URI: %v", err)
	}
	if u.Scheme != "vmess" || u.User.Username() != "11111111-1111-1111-1111-111111111111" || u.Host != "vm.example.com:443" {
		t.Fatalf("unexpected VMess Reality authority: %s", lines[0])
	}
	q := u.Query()
	for k, want := range map[string]string{
		"security": "reality", "pbk": "PUBKEY123", "sid": "abcd",
		"sni": "www.microsoft.com", "fp": "chrome", "type": "tcp", "allowInsecure": "1",
	} {
		if q.Get(k) != want {
			t.Fatalf("query[%q] = %q, want %q (uri=%s)", k, q.Get(k), want, lines[0])
		}
	}
	if u.Fragment != "VMess Reality" {
		t.Fatalf("fragment = %q, want %q", u.Fragment, "VMess Reality")
	}
}

func TestShadowrocketHTTPAndSOCKSAndMieruNormalization(t *testing.T) {
	links := []string{
		"http://alice:p%40ss@http.example.com:8080#HTTP-Auth",
		"https://alice:secret@https.example.com:8443?sni=https.example.com&insecure=1#HTTPS-TLS",
		"socks5://bob:s3cr3t@socks.example.com:1080#SOCKS-Auth",
		"socks5://open.example.com:1080#SOCKS-Open",
		"socks5+tls://bob:s3cr3t@stls.example.com:1081?sni=stls.example.com&insecure=1#SOCKS-TLS",
		"mierus://u1:p1@mieru.example.com?port=9000&profile=MieruNode&protocol=TCP&multiplexing=MULTIPLEXING_LOW",
		"mierus://u2:p2@mieru2.example.com?port=9001&profile=MieruNode&protocol=UDP",
	}
	raw, skipped, err := shadowrocketSubscriptionFromLinks(links)
	if err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	got := decodeB64Sub(t, raw)
	if len(got) != len(links) {
		t.Fatalf("want %d links, got %d: %v", len(links), len(got), got)
	}
	// Plain HTTP preserved
	if got[0] != "http://alice:p%40ss@http.example.com:8080#HTTP-Auth" {
		t.Fatalf("http link = %s", got[0])
	}
	// HTTPS mirrors allowInsecure=1
	if !strings.HasPrefix(got[1], "https://alice:secret@https.example.com:8443?") || !strings.Contains(got[1], "allowInsecure=1") {
		t.Fatalf("https link = %s", got[1])
	}
	// SOCKS5 auth normalized to Sub-Store URI_SOCKS base64(user:pass)@host:port
	wantSocksAuth := "socks://" + url.QueryEscape(base64.StdEncoding.EncodeToString([]byte("bob:s3cr3t"))) + "@socks.example.com:1080#SOCKS-Auth"
	if got[2] != wantSocksAuth {
		t.Fatalf("socks auth = %s, want %s", got[2], wantSocksAuth)
	}
	if got[3] != "socks://open.example.com:1080#SOCKS-Open" {
		t.Fatalf("socks open = %s", got[3])
	}
	if !strings.HasPrefix(got[4], "socks5+tls://bob:s3cr3t@stls.example.com:1081?") || !strings.Contains(got[4], "allowInsecure=1") {
		t.Fatalf("socks5+tls = %s", got[4])
	}
	// Mieru uses profile= (not #fragment) and deduplicates colliding profile names.
	if strings.Contains(got[5], "#") || !strings.Contains(got[5], "profile=MieruNode") {
		t.Fatalf("mieru 1 = %s", got[5])
	}
	if strings.Contains(got[6], "#") || !strings.Contains(got[6], "profile=MieruNode-2") {
		t.Fatalf("mieru 2 = %s", got[6])
	}
}

func TestShadowrocketProxyMapConverterAllProtocols(t *testing.T) {
	cases := []struct {
		name       string
		proxy      map[string]interface{}
		wantPrefix string
		wantSubstr []string
		wantSkip   bool
	}{
		{
			name: "vless-reality",
			proxy: map[string]interface{}{
				"name": "VL-R", "type": "vless", "server": "v.example.com", "port": 443,
				"uuid": "11111111-1111-1111-1111-111111111111", "tls": true, "flow": "xtls-rprx-vision",
				"servername": "www.apple.com", "client-fingerprint": "chrome",
				"reality-opts": map[string]interface{}{"public-key": "PUB", "short-id": "01"},
			},
			wantPrefix: "vless://11111111-1111-1111-1111-111111111111@v.example.com:443?",
			wantSubstr: []string{"security=reality", "pbk=PUB", "sid=01", "flow=xtls-rprx-vision", "sni=www.apple.com", "#VL-R"},
		},
		{
			name: "trojan-reality",
			proxy: map[string]interface{}{
				"name": "TR-R", "type": "trojan", "server": "t.example.com", "port": 443,
				"password": "secret", "sni": "www.bing.com", "client-fingerprint": "chrome",
				"skip-cert-verify": true,
				"reality-opts":     map[string]interface{}{"public-key": "TPUB", "short-id": "ab"},
			},
			wantPrefix: "trojan://secret@t.example.com:443?",
			wantSubstr: []string{"security=reality", "pbk=TPUB", "sid=ab", "sni=www.bing.com", "allowInsecure=1", "#TR-R"},
		},
		{
			name: "vmess-reality",
			proxy: map[string]interface{}{
				"name": "VM-R", "type": "vmess", "server": "vm.example.com", "port": 443,
				"uuid": "22222222-2222-2222-2222-222222222222", "alterId": 0, "cipher": "auto",
				"tls": true, "servername": "www.microsoft.com", "client-fingerprint": "chrome",
				"reality-opts": map[string]interface{}{"public-key": "VPUB", "short-id": "cd"},
			},
			wantPrefix: "vmess://22222222-2222-2222-2222-222222222222@vm.example.com:443?",
			wantSubstr: []string{"security=reality", "pbk=VPUB", "sid=cd", "#VM-R"},
		},
		{
			name: "mieru",
			proxy: map[string]interface{}{
				"name": "Mieru-1", "type": "mieru", "server": "m.example.com", "port": 8443,
				"username": "alice", "password": "pw", "transport": "TCP", "multiplexing": "MULTIPLEXING_HIGH",
			},
			wantPrefix: "mierus://alice:pw@m.example.com?",
			wantSubstr: []string{"port=8443", "protocol=TCP", "profile=Mieru-1", "multiplexing=MULTIPLEXING_HIGH"},
		},
		{
			name: "ssr",
			proxy: map[string]interface{}{
				"name": "SSR-1", "type": "ssr", "server": "ssr.example.com", "port": 8388,
				"cipher": "aes-256-cfb", "password": "pw", "protocol": "origin", "obfs": "plain",
			},
			wantPrefix: "ssr://",
		},
		{
			name: "hysteria-v1",
			proxy: map[string]interface{}{
				"name": "HY1", "type": "hysteria", "server": "hy1.example.com", "port": 443,
				"auth-str": "secret", "up": "50 Mbps", "down": "100 Mbps", "sni": "hy1.example.com",
			},
			wantPrefix: "hysteria://hy1.example.com:443?",
			wantSubstr: []string{"auth=secret", "upmbps=50", "downmbps=100", "#HY1"},
		},
		{
			name: "wireguard",
			proxy: map[string]interface{}{
				"name": "WG-1", "type": "wireguard", "server": "wg.example.com", "port": 51820,
				"private-key": "PRIV", "public-key": "PUB", "ip": "10.0.0.2", "mtu": 1420, "udp": true,
			},
			wantPrefix: "wireguard://PRIV@wg.example.com:51820/?",
			wantSubstr: []string{"publickey=PUB", "address=10.0.0.2%2F32", "mtu=1420", "#WG-1"},
		},
		{
			name:     "tuic-v4-skipped",
			proxy:    map[string]interface{}{"name": "T4", "type": "tuic", "server": "t4.example.com", "port": 443, "token": "tok"},
			wantSkip: true,
		},
		{
			name:       "sudoku-skipped",
			proxy:      map[string]interface{}{"name": "SD", "type": "sudoku", "server": "sd.example.com", "port": 443},
			wantSkip:   true,
			wantSubstr: []string{"no verified Shadowrocket share URI", "?target=mihomo"},
		},
		{
			name:       "trusttunnel-skipped",
			proxy:      map[string]interface{}{"name": "TT", "type": "trusttunnel", "server": "tt.example.com", "port": 443},
			wantSkip:   true,
			wantSubstr: []string{"no verified Shadowrocket share URI", "?target=mihomo"},
		},
		{
			name:       "tsubasa-skipped",
			proxy:      map[string]interface{}{"name": "TS", "type": "tsubasa", "server": "ts.example.com", "port": 443},
			wantSkip:   true,
			wantSubstr: []string{"unsupported by Shadowrocket URI subscription"},
		},
		{
			name:       "naive-skipped",
			proxy:      map[string]interface{}{"name": "NV", "type": "naive", "server": "nv.example.com", "port": 443},
			wantSkip:   true,
			wantSubstr: []string{"no verified Shadowrocket share URI", "?target=mihomo"},
		},
		{
			name:       "shadowquic-skipped",
			proxy:      map[string]interface{}{"name": "SQ", "type": "shadowquic", "server": "sq.example.com", "port": 443},
			wantSkip:   true,
			wantSubstr: []string{"unsupported by Shadowrocket URI subscription"},
		},
		{
			name: "snell-shadowtls-obfs-conflict-skipped",
			proxy: map[string]interface{}{
				"name": "SN", "type": "snell", "server": "sn.example.com", "port": 443,
				"psk": "psk123", "version": 4, "plugin": "shadow-tls",
				"obfs-opts": map[string]interface{}{"mode": "http", "host": "cdn.example.com"},
			},
			wantSkip: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, reason := proxyMapToShadowrocketURI(tc.proxy)
			if tc.wantSkip {
				if u != "" || reason == "" {
					t.Fatalf("expected skip, got uri=%q reason=%q", u, reason)
				}
				for _, sub := range tc.wantSubstr {
					if !strings.Contains(reason, sub) {
						t.Fatalf("skip reason %q missing %q", reason, sub)
					}
				}
				return
			}
			if reason != "" || !strings.HasPrefix(u, tc.wantPrefix) {
				t.Fatalf("got uri=%q reason=%q, want prefix %q", u, reason, tc.wantPrefix)
			}
			for _, sub := range tc.wantSubstr {
				if !strings.Contains(u, sub) {
					t.Fatalf("uri %q missing %q", u, sub)
				}
			}
		})
	}
}

func TestGenerateUserShadowrocketMieruAndRemoteYAMLMirror(t *testing.T) {
	security.InitCredentialKey("test-secret")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{}, &models.Listener{}, &models.ListenerUser{},
		&models.ProxyUser{}, &models.AccessToken{},
		&models.RemoteServer{}, &models.RemoteNodeMirror{}, &models.ProxyUserRemoteNode{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	mieruListener := models.Listener{
		Name: "sr-mieru", Protocol: "mieru", BindAddress: "0.0.0.0", Port: "19443",
		Enabled: true, PublicHost: "m.example.com",
		Config: `{"transport":"TCP","users":{"alice":"mpass123"}}`,
	}
	if err := db.Create(&mieruListener).Error; err != nil {
		t.Fatalf("create mieru listener: %v", err)
	}
	pu := models.ProxyUser{
		Username: "alice", UUID: "11111111-1111-1111-1111-111111111111",
		PasswordEncrypted: func() string { s, _ := security.Encrypt("mpass123"); return s }(),
		SubToken:          "sr-mieru-tok", Enabled: true,
	}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatalf("create proxy user: %v", err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: mieruListener.ID, ProxyUserID: pu.ID}).Error; err != nil {
		t.Fatalf("bind mieru listener: %v", err)
	}

	// Simulate MieruCompiler returning no URI (ClientYAML only).
	gen := func(l models.Listener, host string, creds []user.Credential) ([]string, error) {
		return nil, nil
	}
	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/sub/sr-mieru-tok?target=shadowrocket", nil)
	req.Host = "panel.example.com"

	if !HasUserShadowrocketExtraNodes(db, pu) {
		t.Fatalf("expected HasUserShadowrocketExtraNodes=true for Mieru-bound user")
	}

	raw, err := GenerateUserShadowrocketSubscription(db, pu, req, gen)
	if err != nil {
		t.Fatalf("GenerateUserShadowrocketSubscription(mieru): %v", err)
	}
	lines := decodeB64Sub(t, raw)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "mierus://alice:mpass123@m.example.com?") {
		t.Fatalf("unexpected mieru subscription lines: %v", lines)
	}

	// Access token for Mieru listener must also export mierus://.
	tok := models.AccessToken{Name: "mieru-tok", Token: "acc-mieru", Enabled: true, ListenerID: mieruListener.ID}
	rawTok, err := GenerateAccessTokenShadowrocketSubscription(db, tok, req, gen)
	if err != nil {
		t.Fatalf("GenerateAccessTokenShadowrocketSubscription(mieru): %v", err)
	}
	linesTok := decodeB64Sub(t, rawTok)
	if len(linesTok) != 1 || !strings.HasPrefix(linesTok[0], "mierus://") {
		t.Fatalf("unexpected access token mieru lines: %v", linesTok)
	}
}

func TestShadowrocketLegacyMieruNormalizedToMierus(t *testing.T) {
	links := []string{
		"mieru://alice:p%40ss@127.0.0.1:24112?transport=TCP#MieruLegacy",
		"mieru://bob:secret@[2001:db8::1]:24113?transport=udp#MieruLegacy",
	}
	raw, skipped, err := shadowrocketSubscriptionFromLinks(links)
	if err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	got := decodeB64Sub(t, raw)
	if len(got) != 2 {
		t.Fatalf("want 2 links, got %v", got)
	}
	if got[0] != "mierus://alice:p%40ss@127.0.0.1?port=24112&profile=MieruLegacy&protocol=TCP" {
		t.Fatalf("got[0] = %s", got[0])
	}
	if got[1] != "mierus://bob:secret@[2001:db8::1]?port=24113&profile=MieruLegacy-2&protocol=UDP" {
		t.Fatalf("got[1] = %s", got[1])
	}
}
