package listener

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/certstore"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

// A listener keeps its ID when the admin switches protocol. The durable
// certificate store is keyed by that ID, so a Shadowsocks listener must not
// inherit the pair left behind by a former VLESS/Trojan listener: the SS
// schema has no certificate field and the save was rejected with
// `field "certificate" is not supported for listener protocol "shadowsocks"`.
func TestAutofillListenerDefaultsDoesNotInjectStoredCertIntoSS(t *testing.T) {
	t.Setenv("3M_UI_CERT_DIR", t.TempDir())
	if err := certstore.Save(7, "CERT-PEM", "KEY-PEM"); err != nil {
		t.Fatal(err)
	}
	l := &models.Listener{
		BaseModel:   models.BaseModel{ID: 7},
		Name:        "ss-after-switch",
		Protocol:    "shadowsocks",
		Port:        "443",
		BindAddress: "0.0.0.0",
		Config:      `{"cipher":"aes-128-gcm","password":"pw"}`,
	}
	if err := AutofillListenerDefaults(l); err != nil {
		t.Fatal(err)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(l.Config), &cfg); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"certificate", "private-key", "private_key"} {
		if _, ok := cfg[key]; ok {
			t.Fatalf("shadowsocks config must not inherit a stored %s: %s", key, l.Config)
		}
	}
}

// The same store must still hydrate protocols that terminate TLS.
func TestAutofillListenerDefaultsRestoresStoredCertForTLSProtocol(t *testing.T) {
	t.Setenv("3M_UI_CERT_DIR", t.TempDir())
	if err := certstore.Save(8, "CERT-PEM", "KEY-PEM"); err != nil {
		t.Fatal(err)
	}
	l := &models.Listener{
		BaseModel:   models.BaseModel{ID: 8},
		Name:        "trojan",
		Protocol:    "trojan",
		Port:        "443",
		BindAddress: "0.0.0.0",
		Config:      `{"users":[{"username":"u","password":"p"}],"security_layer":"tls"}`,
	}
	if err := AutofillListenerDefaults(l); err != nil {
		t.Fatal(err)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(l.Config), &cfg); err != nil {
		t.Fatal(err)
	}
	cert, _ := cfg["certificate"].(string)
	key, _ := cfg["private-key"].(string)
	if strings.TrimSpace(cert) != "CERT-PEM" || strings.TrimSpace(key) != "KEY-PEM" {
		t.Fatalf("stored pair not restored: %s", l.Config)
	}
}
