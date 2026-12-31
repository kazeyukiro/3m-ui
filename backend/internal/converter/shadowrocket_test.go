package converter

import (
	"encoding/base64"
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
	_, skippedWebRTC, err := shadowrocketSubscriptionFromLinks([]string{
		"hysteria2://pw@hy2.example.com:443?obfs=webrtc&obfs-password=opw#hy",
	})
	if err == nil || skippedWebRTC != 1 {
		t.Fatalf("webrtc hysteria2 must be skipped for Shadowrocket, skipped=%d err=%v", skippedWebRTC, err)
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
