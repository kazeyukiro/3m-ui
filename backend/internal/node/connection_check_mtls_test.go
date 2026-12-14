package node

import (
	"errors"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gopkg.in/yaml.v3"
)

const (
	testDiagCert = "-----BEGIN CERTIFICATE-----\nDIAG-CLIENT-CERT\n-----END CERTIFICATE-----"
	testDiagKey  = "-----BEGIN PRIVATE KEY-----\nDIAG-CLIENT-KEY\n-----END PRIVATE KEY-----"
)

func parseSingleProxy(t *testing.T, raw string) map[string]any {
	t.Helper()
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("parse client yaml: %v", err)
	}
	if len(doc.Proxies) != 1 {
		t.Fatalf("expected one proxy, got %d", len(doc.Proxies))
	}
	return doc.Proxies[0]
}

func TestConnectionClientYAMLRequiresClientCertificate(t *testing.T) {
	db := checkTestDB(t)
	svc := NewService(db, "", nil)
	l := models.Listener{
		Name: "mtls", Protocol: "vless", Port: "12345", PublicHost: "node.example.com", Enabled: true,
		Config: `{"users":[{"username":"test","uuid":"6f2294b8-a47c-4c73-9bea-7aa4ebca6c50"}],"client-auth-type":"require-and-verify"}`,
	}
	if _, err := svc.connectionClientYAML(l); !errors.Is(err, errClientCertificateRequired) {
		t.Fatalf("expected client certificate requirement, got %v", err)
	}
}

func TestConnectionClientYAMLRequireAnyNeedsClientCertificate(t *testing.T) {
	db := checkTestDB(t)
	svc := NewService(db, "", nil)
	l := models.Listener{
		Name: "mtls-any", Protocol: "vless", Port: "12345", PublicHost: "node.example.com", Enabled: true,
		Config: `{"users":[{"username":"test","uuid":"6f2294b8-a47c-4c73-9bea-7aa4ebca6c50"}],"client-auth-type":"require-any"}`,
	}
	if _, err := svc.connectionClientYAML(l); !errors.Is(err, errClientCertificateRequired) {
		t.Fatalf("require-any must also report a missing client certificate, got %v", err)
	}
}

func TestConnectionClientYAMLVerifyIfGivenDoesNotRequireCertificate(t *testing.T) {
	db := checkTestDB(t)
	svc := NewService(db, "", nil)
	l := models.Listener{
		Name: "mtls-optional", Protocol: "vless", Port: "12345", PublicHost: "node.example.com", Enabled: true,
		Config: `{"users":[{"username":"test","uuid":"6f2294b8-a47c-4c73-9bea-7aa4ebca6c50"}],"client-auth-type":"verify-if-given"}`,
	}
	raw, err := svc.connectionClientYAML(l)
	if err != nil {
		t.Fatalf("verify-if-given must not require a client certificate: %v", err)
	}
	proxy := parseSingleProxy(t, raw)
	if _, ok := proxy["certificate"]; ok {
		t.Fatal("client yaml unexpectedly carried a certificate")
	}
}

func TestConnectionClientYAMLInjectsDiagnosticClientCertificate(t *testing.T) {
	db := checkTestDB(t)
	svc := NewService(db, "", nil)
	l := models.Listener{
		Name: "mtls-with-cert", Protocol: "vless", Port: "12345", PublicHost: "node.example.com", Enabled: true,
		Config:         `{"users":[{"username":"test","uuid":"6f2294b8-a47c-4c73-9bea-7aa4ebca6c50"}],"client-auth-type":"require-and-verify"}`,
		DiagClientCert: testDiagCert, DiagClientKey: testDiagKey,
	}
	raw, err := svc.connectionClientYAML(l)
	if err != nil {
		t.Fatalf("diagnostic export failed: %v", err)
	}
	proxy := parseSingleProxy(t, raw)
	if proxy["certificate"] != testDiagCert {
		t.Fatalf("certificate not injected: %v", proxy["certificate"])
	}
	if proxy["private-key"] != testDiagKey {
		t.Fatalf("private-key not injected: %v", proxy["private-key"])
	}
}

// The diagnostic credential lives only on the listener row. The exported
// subscription/share YAML is produced by other code paths and must stay clean,
// so asking the normal share builder after a diagnostic export still yields a
// proxy without client credentials.
func TestDiagnosticClientCertificateIsNotPartOfShareExport(t *testing.T) {
	db := checkTestDB(t)
	svc := NewService(db, "", nil)
	l := models.Listener{
		Name: "mtls-share", Protocol: "vless", Port: "12345", PublicHost: "node.example.com", Enabled: true,
		Config:         `{"users":[{"username":"test","uuid":"6f2294b8-a47c-4c73-9bea-7aa4ebca6c50"}],"client-auth-type":"require-and-verify"}`,
		DiagClientCert: testDiagCert, DiagClientKey: testDiagKey,
	}
	if _, err := svc.connectionClientYAML(l); err != nil {
		t.Fatalf("diagnostic export failed: %v", err)
	}
	shareYAML, err := svc.exportedClientYAML(l)
	if err != nil {
		t.Fatalf("share export failed: %v", err)
	}
	proxy := parseSingleProxy(t, shareYAML)
	if _, ok := proxy["certificate"]; ok {
		t.Fatal("share export leaked the diagnostic client certificate")
	}
	if _, ok := proxy["private-key"]; ok {
		t.Fatal("share export leaked the diagnostic client key")
	}
}
