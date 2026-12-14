package listener

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestValidateModelDiagnosticClientCredentialPair(t *testing.T) {
	base := func() *models.Listener {
		return &models.Listener{
			Name: "mtls", Protocol: "vless", Port: "443",
			Config: `{"client-auth-type":"require-and-verify"}`,
		}
	}

	certOnly := base()
	certOnly.DiagClientCert = "-----BEGIN CERTIFICATE-----\nX\n-----END CERTIFICATE-----"
	if err := ValidateModel(certOnly); err == nil || !strings.Contains(err.Error(), "together") {
		t.Fatalf("certificate without key must be rejected, got %v", err)
	}

	keyOnly := base()
	keyOnly.DiagClientKey = "-----BEGIN PRIVATE KEY-----\nY\n-----END PRIVATE KEY-----"
	if err := ValidateModel(keyOnly); err == nil || !strings.Contains(err.Error(), "together") {
		t.Fatalf("key without certificate must be rejected, got %v", err)
	}

	both := base()
	both.DiagClientCert = "cert"
	both.DiagClientKey = "key"
	if err := ValidateModel(both); err != nil {
		t.Fatalf("complete diagnostic pair should be accepted: %v", err)
	}

	unsupported := &models.Listener{
		Name: "ss", Protocol: "shadowsocks", Port: "443",
		Config:         `{"cipher":"aes-128-gcm","password":"secret"}`,
		DiagClientCert: "cert", DiagClientKey: "key",
	}
	if err := ValidateModel(unsupported); err == nil || !strings.Contains(err.Error(), "does not support client authentication") {
		t.Fatalf("protocol without client-auth must reject the diagnostic pair, got %v", err)
	}

	empty := base()
	empty.DiagClientCert = "   "
	empty.DiagClientKey = "  "
	if err := ValidateModel(empty); err != nil {
		t.Fatalf("whitespace-only pair should be treated as empty: %v", err)
	}
}

func TestDiagnosticClientCredentialPersistsOnCreateAndUpdate(t *testing.T) {
	dir := t.TempDir()
	db, err := database.InitDB(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	svc := NewService(db, filepath.Join(dir, "config.yaml"), noopApplier{})

	l := models.Listener{
		Name: "mtls-node", Protocol: "vless", Port: "18443", BindAddress: "0.0.0.0",
		Enabled: true, Config: `{"client-auth-type":"require-and-verify"}`,
		DiagClientCert: "cert-one", DiagClientKey: "key-one",
	}
	if err := svc.Create(&l); err != nil {
		t.Fatalf("create: %v", err)
	}
	var got models.Listener
	if err := db.First(&got, l.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.DiagClientCert != "cert-one" || got.DiagClientKey != "key-one" {
		t.Fatalf("diagnostic credential not persisted on create: %+v", got)
	}

	update := l
	update.DiagClientCert = "cert-two"
	update.DiagClientKey = "key-two"
	if err := svc.Update(&update); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := db.First(&got, l.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.DiagClientCert != "cert-two" || got.DiagClientKey != "key-two" {
		t.Fatalf("diagnostic credential not persisted on update: %+v", got)
	}
}

// The diagnostic credential is panel-only metadata and must never be emitted
// into the serving listener configuration.
func TestGenerateConfigYAMLExcludesDiagnosticClientCredential(t *testing.T) {
	raw, err := GenerateConfigYAML([]models.Listener{{
		Name: "mtls-node", Type: "vless", Protocol: "vless", Listen: "0.0.0.0", BindAddress: "0.0.0.0",
		Port: "18444", Enabled: true,
		Config:         `{"users":[{"username":"test","uuid":"6f2294b8-a47c-4c73-9bea-7aa4ebca6c50"}],"client-auth-type":"require-and-verify"}`,
		DiagClientCert: "DIAG-CERT-MARKER", DiagClientKey: "DIAG-KEY-MARKER",
	}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if strings.Contains(raw, "DIAG-CERT-MARKER") || strings.Contains(raw, "DIAG-KEY-MARKER") {
		t.Fatalf("diagnostic credential leaked into listener config:\n%s", raw)
	}
}
