package listener

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/certstore"
	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestGenerateCertificateMaterialCustom(t *testing.T) {
	out, err := GenerateCertificateMaterial(MaterialOptions{
		Primary: "vpn.example.com",
		Hosts:   []string{"alt.example.com, 198.51.100.7"},
		Days:    90,
	})
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := out["certificate"].(string)
	key, _ := out["private-key"].(string)
	if !strings.Contains(cert, "BEGIN CERTIFICATE") || !strings.Contains(key, "BEGIN EC PRIVATE KEY") {
		t.Fatalf("unexpected PEM pair: %v", out)
	}
	info := certutil.InspectCertPEM(cert)
	if !info.Valid || !info.PanelSelfSigned || info.CommonName != "vpn.example.com" || info.ValidityDays != 90 {
		t.Fatalf("unexpected generated cert: %+v", info)
	}
	if out["validity_days"] != 90 || out["panel_self_signed"] != true {
		t.Fatalf("unexpected metadata: %+v", out)
	}
}

func TestGenerateCertificateMaterialRejectsTooLong(t *testing.T) {
	if _, err := GenerateCertificateMaterial(MaterialOptions{Primary: "a.example.com", Days: 399}); err == nil {
		t.Fatal("expected 399 days to be rejected")
	}
}

func TestAutofillClearSelfSignedDeletesDiskMirror(t *testing.T) {
	t.Setenv("3M_UI_CERT_DIR", t.TempDir())
	oldCert, oldKey, err := certutil.GenerateSelfSignedWithValidity("old.example.com", 365*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := certstore.Save(9, oldCert, oldKey); err != nil {
		t.Fatal(err)
	}
	l := &models.Listener{
		BaseModel:   models.BaseModel{ID: 9},
		Name:        "trojan-clear",
		Protocol:    "trojan",
		Port:        "9443",
		BindAddress: "0.0.0.0",
		Config:      `{"users":[{"username":"u","password":"p"}],"sni":"new.example.com","_clear_self_signed_cert":true}`,
	}
	if err := AutofillListenerDefaults(l); err != nil {
		t.Fatal(err)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(l.Config), &cfg); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["_clear_self_signed_cert"]; ok {
		t.Fatalf("clear flag leaked into saved config: %s", l.Config)
	}
	newCert, _ := cfg["certificate"].(string)
	if newCert == "" || newCert == oldCert {
		t.Fatal("expected a freshly generated certificate distinct from the cleared one")
	}
	info := certutil.InspectCertPEM(newCert)
	if !info.PanelSelfSigned || info.CommonName != "new.example.com" {
		t.Fatalf("unexpected replacement cert: %+v", info)
	}
	diskCert, diskKey, ok := certstore.Load(9)
	if !ok || diskCert != newCert || diskKey == "" {
		t.Fatal("disk mirror must be replaced with the new certificate, not the cleared one")
	}
}

// Generate a self-signed cert without the panel's O=3m-ui tag to make sure the
// clear action cannot silently delete an operator-supplied certificate.
func nonPanelSelfSignedPEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "external.example.com", Organization: []string{"External CA"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestAutofillClearSelfSignedRefusesExternalCert(t *testing.T) {
	t.Setenv("3M_UI_CERT_DIR", t.TempDir())
	extCert := nonPanelSelfSignedPEM(t)
	if err := certstore.Save(10, extCert, "EXTERNAL-KEY"); err != nil {
		t.Fatal(err)
	}
	l := &models.Listener{
		BaseModel:   models.BaseModel{ID: 10},
		Name:        "trojan-external",
		Protocol:    "trojan",
		Port:        "443",
		BindAddress: "0.0.0.0",
		Config:      `{"users":[{"username":"u","password":"p"}],"_clear_self_signed_cert":true}`,
	}
	err := AutofillListenerDefaults(l)
	if err == nil || !strings.Contains(err.Error(), "not panel-generated") {
		t.Fatalf("expected refusal for external cert, got: %v", err)
	}
	diskCert, _, ok := certstore.Load(10)
	if !ok || diskCert != extCert {
		t.Fatal("external certificate must not be deleted")
	}
}
