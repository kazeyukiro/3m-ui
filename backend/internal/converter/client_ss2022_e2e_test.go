package converter_test

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/node"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

func seedUserListener(t *testing.T, listener models.Listener, username string) (*gorm.DB, *models.ProxyUser) {
	t.Helper()
	db := setupTestDB(t)
	if err := db.Create(&listener).Error; err != nil {
		t.Fatalf("create listener: %v", err)
	}
	pu := &models.ProxyUser{
		Username: username,
		UUID:     "11111111-1111-1111-1111-111111111111",
		Enabled:  true,
	}
	if err := db.Create(pu).Error; err != nil {
		t.Fatalf("create proxy user: %v", err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: listener.ID, ProxyUserID: pu.ID}).Error; err != nil {
		t.Fatalf("bind user: %v", err)
	}
	return db, pu
}

// The Mihomo subscription (the one sub-store converts from) must carry the
// per-user 2022 password "serverPSK:userPSK". Only the panel's own Loon export
// did, which is why the same node worked there and failed after conversion.
func TestMihomoSubscriptionCarriesSS2022UserKey(t *testing.T) {
	l := models.Listener{
		Name: "ss-2022", Protocol: "shadowsocks", Port: "21003", Enabled: true,
		Config: `{"cipher":"2022-blake3-aes-128-gcm","password":"srvPSK==","users":{"alice":"userPSK=="}}`,
	}
	db, pu := seedUserListener(t, l, "alice")

	raw, err := converter.GenerateUserRawConfig(db, *pu, nil)
	if err != nil {
		t.Fatalf("generate mihomo subscription: %v", err)
	}
	var doc struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse subscription: %v", err)
	}
	if len(doc.Proxies) != 1 {
		t.Fatalf("expected 1 proxy, got %d:\n%s", len(doc.Proxies), raw)
	}
	if got := doc.Proxies[0]["password"]; got != "srvPSK==:userPSK==" {
		t.Fatalf("mihomo subscription password = %v, want serverPSK:userPSK\n%s", got, raw)
	}
	if got := doc.Proxies[0]["cipher"]; got != "2022-blake3-aes-128-gcm" {
		t.Fatalf("cipher = %v", got)
	}
}

// The panel's native Loon export already worked; keep it identical.
func TestLoonSubscriptionSS2022UserKey(t *testing.T) {
	l := models.Listener{
		Name: "ss-2022", Protocol: "shadowsocks", Port: "21003", Enabled: true,
		Config: `{"cipher":"2022-blake3-aes-128-gcm","password":"srvPSK==","users":{"alice":"userPSK=="}}`,
	}
	db, pu := seedUserListener(t, l, "alice")

	raw, err := converter.GenerateUserLoonSubscription(db, *pu, nil, node.ClientURIsWithCredentials)
	if err != nil {
		t.Fatalf("generate loon subscription: %v", err)
	}
	if !strings.Contains(string(raw), `2022-blake3-aes-128-gcm,"srvPSK==:userPSK=="`) {
		t.Fatalf("loon line lost the per-user PSK:\n%s", raw)
	}
}

// VLESS Encryption is client-only config; Loon needs it split into
// encryption-mode / encryption-rtt / encryption-public-keys.
func TestLoonSubscriptionEmitsVLESSEncryption(t *testing.T) {
	l := models.Listener{
		Name: "vless-enc", Protocol: "vless", Port: "443", Enabled: true,
		Config: `{"flow":"xtls-rprx-vision","users":[{"username":"alice","uuid":"11111111-1111-1111-1111-111111111111"}],"encryption":"mlkem768x25519plus.native.0rtt.100-111-1111.75-0-111.MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY"}`,
	}
	db, pu := seedUserListener(t, l, "alice")

	raw, err := converter.GenerateUserLoonSubscription(db, *pu, nil, node.ClientURIsWithCredentials)
	if err != nil {
		t.Fatalf("generate loon subscription: %v", err)
	}
	for _, want := range []string{
		"encryption-mode=native",
		"encryption-rtt=0rtt",
		"encryption-public-keys=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY",
		"encryption-padding=100-111-1111.75-0-111",
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("loon line missing %q:\n%s", want, raw)
		}
	}
}
