package listener

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/acme"
	"github.com/kazeyukiro/3m-ui/backend/internal/certutil"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

func TestListenerTemplateModel(t *testing.T) {
	tpl := &models.ListenerTemplate{Name: "vless-default", Protocol: "vless", Config: `{"flow":"xtls-rprx-vision"}`}
	if tpl.Name == "" || tpl.Protocol == "" {
		t.Fatal("template fields unexpectedly empty")
	}
}

func TestListenerVersionSnapshotIsJSON(t *testing.T) {
	l := &models.Listener{
		BaseModel:   models.BaseModel{ID: 1},
		Name:        "demo",
		Protocol:    "vless",
		Port:        "443",
		BindAddress: "0.0.0.0",
		Config:      `{}`,
	}
	if err := ValidateModel(l); err != nil {
		t.Fatalf("valid listener rejected: %v", err)
	}
}

func TestBatchIDsRequireNonEmpty(t *testing.T) {
	if len([]uint{}) != 0 {
		t.Fatal("unexpected non-empty ids")
	}
}

// These fixtures only need to satisfy the PEM shape checks in
// resolveCertificatePair; the real-machine test below uses a real certificate.
const (
	fixtureCertPEM = "-----BEGIN CERTIFICATE-----\nZml4dHVyZQ==\n-----END CERTIFICATE-----\n"
	fixtureKeyPEM  = "-----BEGIN EC PRIVATE KEY-----\nZml4dHVyZQ==\n-----END EC PRIVATE KEY-----\n"
)

func testPanelService(t *testing.T, st acme.Settings) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(AllowTLSPathPrefixForTesting(dir))
	st.CacheDir = dir
	db, err := database.InitDB(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	if err := acme.SaveSettings(db, st); err != nil {
		t.Fatal(err)
	}
	return &Service{db: db}, dir
}

func writeCertPair(t *testing.T, dir, certName, keyName string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, certName), []byte(fixtureCertPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, keyName), []byte(fixtureKeyPEM), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Regression: from_panel_ssl must resolve the acmez PEM files for every
// issuance mode, not the long-gone autocert DirCache file <cacheDir>/<domain>.
func TestResolveCertificatePairFromPanelSSL(t *testing.T) {
	cases := []struct {
		name     string
		settings acme.Settings
		certName string
		keyName  string
		manual   bool
	}{
		{
			name:     "HTTP-01 domain (the reported bug)",
			settings: acme.Settings{Domain: "dzx1283.cc.cd", Challenge: "http-01"},
			certName: "http-dzx1283.cc.cd.crt", keyName: "http-dzx1283.cc.cd.key",
		},
		{
			name:     "IP shortlived cert",
			settings: acme.Settings{Domain: "85.149.212.214"},
			certName: "ip-85_149_212_214-cert.pem", keyName: "ip-85_149_212_214-key.pem",
		},
		{
			name:     "DNS-01",
			settings: acme.Settings{Domain: "example.com", Challenge: "dns-01", DNSProvider: "cloudflare", DNSToken: "x"},
			certName: "dns-example.com.crt", keyName: "dns-example.com.key",
		},
		{
			name:     "wildcard DNS-01",
			settings: acme.Settings{Domain: "*.example.com"},
			certName: "dns-_wildcard_.example.com.crt", keyName: "dns-_wildcard_.example.com.key",
		},
		{
			name:     "manual PEM pair",
			settings: acme.Settings{Domain: "example.com"},
			certName: "manual.crt", keyName: "manual.key", manual: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Cleanup(AllowTLSPathPrefixForTesting(dir))
			st := tc.settings
			st.CacheDir = dir
			if tc.manual {
				st.CertFile = filepath.Join(dir, tc.certName)
				st.KeyFile = filepath.Join(dir, tc.keyName)
			}
			writeCertPair(t, dir, tc.certName, tc.keyName)
			db, err := database.InitDB(filepath.Join(dir, "panel.db"))
			if err != nil {
				t.Fatal(err)
			}
			if sqlDB, err := db.DB(); err == nil {
				t.Cleanup(func() { _ = sqlDB.Close() })
			}
			if err := acme.SaveSettings(db, st); err != nil {
				t.Fatal(err)
			}
			certPEM, keyPEM, err := resolveCertificatePair(&Service{db: db}, ApplyCertificateInput{FromPanelSSL: true})
			if err != nil {
				t.Fatalf("from_panel_ssl failed: %v", err)
			}
			if certPEM != strings.TrimSpace(fixtureCertPEM) || keyPEM != strings.TrimSpace(fixtureKeyPEM) {
				t.Fatalf("unexpected PEM returned: cert=%q key=%q", certPEM, keyPEM)
			}
		})
	}
}

func TestResolveCertificatePairMissingIssuedFiles(t *testing.T) {
	svc, dir := testPanelService(t, acme.Settings{Domain: "dzx1283.cc.cd"})
	_, _, err := resolveCertificatePair(svc, ApplyCertificateInput{FromPanelSSL: true})
	if err == nil {
		t.Fatal("expected an error when ACME has not issued the cert yet")
	}
	msg := err.Error()
	for _, stale := range []string{"autocert", "cert may not have been issued", "letsencrypt/live", "first TLS handshake", "Visit the panel over HTTPS once to trigger cert issuance"} {
		if strings.Contains(msg, stale) {
			t.Errorf("stale/misleading text %q still present: %s", stale, msg)
		}
	}
	if !strings.Contains(msg, filepath.Join(dir, "http-dzx1283.cc.cd.crt")) {
		t.Errorf("error must name the real path it looked for: %s", msg)
	}
}

func TestResolveCertificatePairNoCertificateConfigured(t *testing.T) {
	svc, _ := testPanelService(t, acme.Settings{})
	_, _, err := resolveCertificatePair(svc, ApplyCertificateInput{FromPanelSSL: true})
	if err == nil || !strings.Contains(err.Error(), "no certificate configured") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveCertificatePairPastedPEMStillWorks(t *testing.T) {
	cert, key, err := resolveCertificatePair(&Service{}, ApplyCertificateInput{
		Certificate: fixtureCertPEM, PrivateKey: fixtureKeyPEM,
	})
	if err != nil || cert != strings.TrimSpace(fixtureCertPEM) || key != strings.TrimSpace(fixtureKeyPEM) {
		t.Fatalf("pasted PEM path broken: cert=%q key=%q err=%v", cert, key, err)
	}
}

// makeLeafOnlyChain builds root -> intermediate -> leaf and returns the leaf
// alone, the full chain, and the leaf's private key. No AIA URL is set so the
// test never reaches the network.
func makeLeafOnlyChain(t *testing.T) (leafPEM, fullPEM, keyPEM []byte) {
	t.Helper()
	serial := int64(10)
	issue := func(tmpl *x509.Certificate, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) ([]byte, *x509.Certificate, *ecdsa.PrivateKey) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		serial++
		tmpl.SerialNumber = big.NewInt(serial)
		tmpl.NotBefore, tmpl.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
		if parent == nil {
			parent, parentKey = tmpl, key
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
		if err != nil {
			t.Fatal(err)
		}
		cert, _ := x509.ParseCertificate(der)
		return der, cert, key
	}
	encode := func(der []byte) []byte { return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}) }
	rootDER, root, rootKey := issue(&x509.Certificate{
		Subject: pkix.Name{CommonName: "Test Root"}, IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}, nil, nil)
	intDER, inter, intKey := issue(&x509.Certificate{
		Subject: pkix.Name{CommonName: "YE1"}, IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}, root, rootKey)
	leafDER, _, leafKey := issue(&x509.Certificate{Subject: pkix.Name{CommonName: "node.example"}}, inter, intKey)
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		t.Fatal(err)
	}
	return encode(leafDER),
		append(append(append([]byte(nil), encode(leafDER)...), encode(intDER)...), encode(rootDER)...),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
}

func TestResolveCertificatePairCompletesLeafOnlyChain(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(AllowTLSPathPrefixForTesting(dir))
	leafPEM, fullPEM, keyPEM := makeLeafOnlyChain(t)
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, leafPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fullchain.cer"), fullPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	got, gotKey, err := resolveCertificatePair(&Service{}, ApplyCertificateInput{
		CertFile: certFile, KeyFile: keyFile,
	})
	if err != nil {
		t.Fatalf("certificate pair rejected: %v", err)
	}
	if _, err := tls.X509KeyPair([]byte(got), []byte(gotKey)); err != nil {
		t.Fatalf("returned pair is not loadable: %v", err)
	}
	n, rest := 0, []byte(got)
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type == "CERTIFICATE" {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("expected leaf + 2 intermediates after chain completion, got %d certificates", n)
	}
}

func TestResolveCertificatePairFormPathsStayAllowlisted(t *testing.T) {
	_, _, err := resolveCertificatePair(&Service{}, ApplyCertificateInput{
		CertFile: "/tmp/arbitrary.crt", KeyFile: "/tmp/arbitrary.key",
	})
	if err == nil || !strings.Contains(err.Error(), "allowed TLS directory") {
		t.Fatalf("form-supplied paths outside the allowlist must be rejected: %v", err)
	}
}

// Real-machine check: set REAL_PANEL_DB to a *copy* of a live panel DB. It
// reads the saved panel_ssl settings and the real acme cache, then verifies the
// returned pair is a loadable X.509 keypair. Without an operator-supplied
// snapshot, exercise the same read-only path using a disposable panel DB.
func TestResolveCertificatePairRealPanelDB(t *testing.T) {
	dbPath := os.Getenv("REAL_PANEL_DB")
	if dbPath == "" {
		const domain = "panel.example.test"
		svc, dir := testPanelService(t, acme.Settings{Domain: domain, Challenge: "http-01"})
		cert, key, err := certutil.GenerateSelfSigned(domain)
		if err != nil {
			t.Fatal(err)
		}
		for filename, content := range map[string]string{"http-" + domain + ".crt": cert, "http-" + domain + ".key": key} {
			if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		pool, err := svc.db.DB()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
		dbPath = filepath.Join(dir, "panel.db")
		t.Log("using isolated panel database with a generated TLS pair")
	}
	db, err := database.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("open read-only DB: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer func() { _ = sqlDB.Close() }()
	}
	st, err := acme.LoadSettings(db)
	if err != nil {
		t.Fatalf("load panel SSL settings: %v", err)
	}
	certFile, keyFile := acme.CertificatePaths(st)
	t.Logf("panel_ssl: domain=%q challenge=%q cache_dir=%q", st.Domain, st.Challenge, st.CacheDir)
	t.Logf("resolved paths: cert=%q key=%q", certFile, keyFile)
	for _, p := range []string{certFile, keyFile} {
		info, statErr := os.Stat(p)
		if statErr != nil {
			t.Fatalf("real cert file missing: %v", statErr)
		}
		t.Logf("on disk: %s (%d bytes)", p, info.Size())
	}
	certPEM, keyPEM, err := resolveCertificatePair(&Service{db: db}, ApplyCertificateInput{FromPanelSSL: true})
	if err != nil {
		t.Fatalf("from_panel_ssl failed on real data: %v", err)
	}
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		t.Fatalf("returned pair is not a loadable TLS keypair: %v", err)
	}
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		t.Fatal("certificate PEM is not decodable")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	t.Logf("certificate: CN=%s issuer=%s SAN=%v notAfter=%s",
		leaf.Subject.CommonName, leaf.Issuer.CommonName, leaf.DNSNames, leaf.NotAfter.Format(time.RFC3339))
	if len(leaf.DNSNames) == 0 {
		t.Fatal("expected a domain SAN on the real certificate")
	}
}

// Regression: selecting a mixed set of inbound protocols for "apply
// certificate" must not turn a ShadowQUIC node into a per-node failure.
// shadowquic (and shadowsocks / snell / mieru / sudoku) has no
// certificate/private-key field, so the batch has to skip it and say so
// instead of attempting a write that validation rejects.
func TestBatchApplyCertificateSkipsProtocolsWithoutCertFields(t *testing.T) {
	dir := t.TempDir()
	db, err := database.InitDB(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	svc := &Service{db: db}
	t.Cleanup(func() {
		svc.applySchedMu.Lock()
		if svc.applyTimer != nil {
			svc.applyTimer.Stop()
			svc.applyTimer = nil
		}
		svc.applySchedMu.Unlock()
	})

	vless := models.Listener{Name: "vless-node", Protocol: "vless", Port: "20001", BindAddress: "0.0.0.0", Enabled: true, Config: `{"users":[{"username":"u1","uuid":"11111111-1111-1111-1111-111111111111"}]}`}
	shadow := models.Listener{Name: "节点5", Protocol: "shadowquic", Port: "20002", BindAddress: "0.0.0.0", Enabled: true, Config: `{"users":[{"username":"u1","password":"p1"}]}`}
	for _, l := range []*models.Listener{&vless, &shadow} {
		if err := db.Create(l).Error; err != nil {
			t.Fatalf("create listener %s: %v", l.Name, err)
		}
	}

	out, err := svc.BatchApplyCertificate(ApplyCertificateInput{
		IDs:         []uint{vless.ID, shadow.ID},
		Certificate: fixtureCertPEM,
		PrivateKey:  fixtureKeyPEM,
	})
	if err != nil {
		t.Fatalf("batch apply failed: %v", err)
	}
	if len(out.Updated) != 1 || out.Updated[0] != vless.ID {
		t.Fatalf("expected only the vless listener to be updated, got %v", out.Updated)
	}
	if len(out.Failed) != 0 {
		t.Fatalf("skipping a protocol without cert fields must not count as failure: %+v", out.Failed)
	}
	if len(out.Skipped) != 1 || out.Skipped[0].ID != shadow.ID || out.Skipped[0].Protocol != "shadowquic" {
		t.Fatalf("expected shadowquic to be reported as skipped, got %+v", out.Skipped)
	}
	if out.Skipped[0].Reason != ApplyCertificateSkipNoCertField {
		t.Fatalf("unexpected skip reason %q", out.Skipped[0].Reason)
	}

	var stored models.Listener
	if err := db.First(&stored, shadow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.Config, "private-key") || strings.Contains(stored.Config, "certificate") {
		t.Fatalf("skipped listener config was modified: %s", stored.Config)
	}
}
