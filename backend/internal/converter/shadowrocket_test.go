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
		"https://alice:secret@naive.example.com:443#PlainHTTPS",
		"vless://11111111-1111-1111-1111-111111111111@vless.example.com:443?type=tcp&security=tls#VLESS-1",
	}
	raw, skipped, err := shadowrocketSubscriptionFromLinks(links)
	if err != nil {
		t.Fatalf("unexpected error for mixed links: %v", err)
	}
	if skipped != 3 {
		t.Fatalf("skipped = %d, want 3 (two naive+ URIs and one bare https:// URI)", skipped)
	}
	got := decodeB64Sub(t, raw)
	if len(got) != 1 {
		t.Fatalf("kept links = %v, want exactly 1", got)
	}
	body := got[0]
	if strings.Contains(body, "naive") || strings.Contains(body, "alice") {
		t.Fatalf("unverified Naive/https share URI leaked into Shadowrocket output:\n%s", body)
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
