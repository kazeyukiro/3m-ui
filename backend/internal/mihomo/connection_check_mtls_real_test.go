package mihomo

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func mTLSTestMaterial(t *testing.T) (caPEM, serverCertPEM, serverKeyPEM, clientCertPEM, clientKeyPEM string) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "3m-ui test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(cn string, usage x509.ExtKeyUsage) (string, string) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{
			SerialNumber: big.NewInt(time.Now().UnixNano()),
			Subject:      pkix.Name{CommonName: cn},
			NotBefore:    time.Now().Add(-time.Hour),
			NotAfter:     time.Now().Add(time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage:  []x509.ExtKeyUsage{usage},
			DNSNames:     []string{"localhost"},
			IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		}
		der, err := x509.CreateCertificate(rand.Reader, template, caTemplate, &key.PublicKey, caKey)
		if err != nil {
			t.Fatal(err)
		}
		keyDER, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		cert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
		return cert, keyPEM
	}
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	serverCert, serverKey := issue("localhost", x509.ExtKeyUsageServerAuth)
	clientCert, clientKey := issue("3m-ui diagnostic client", x509.ExtKeyUsageClientAuth)
	return ca, serverCert, serverKey, clientCert, clientKey
}

// A listener that requires client certificates must pass when the exported
// client profile carries the certificate/private-key pair (produced by the
// panel's diagnostic credential), and fail without it.
func TestRealMihomoConnectionCheckMTLSClientCertificate(t *testing.T) {
	binary := os.Getenv("MIHOMO_TEST_BINARY")
	if binary == "" {
		t.Skip("set MIHOMO_TEST_BINARY for isolated real-core tests")
	}
	t.Cleanup(AllowBinaryPathPrefixForTesting(filepath.Dir(binary)))
	caPEM, serverCert, serverKey, clientCert, clientKey := mTLSTestMaterial(t)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(204)
	}))
	defer target.Close()

	reserve, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := reserve.LocalAddr().(*net.UDPAddr).Port
	reserve.Close()

	listener := map[string]any{
		"name": "mtls", "type": "hysteria2", "listen": "127.0.0.1", "port": port,
		"users":            map[string]any{"test": "disposable-test-password"},
		"certificate":      serverCert,
		"private-key":      serverKey,
		"client-auth-type": "require-and-verify",
		"client-auth-cert": caPEM,
	}
	raw, err := yaml.Marshal(map[string]any{"listeners": []map[string]any{listener}, "rules": []string{"MATCH,DIRECT"}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	pm := NewProcessManager(binary, path)
	if err := pm.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pm.Stop() })

	if err := (&Service{pm: pm}).waitForListeners(string(raw)); err != nil {
		t.Fatal(err)
	}
	baseProxy := func() map[string]any {
		return map[string]any{
			"name": "node-check", "type": "hysteria2", "server": "127.0.0.1", "port": port,
			"password": "disposable-test-password", "sni": "localhost", "skip-cert-verify": true,
		}
	}
	run := func(proxy map[string]any) ConnectionCheck {
		clientYAML, err := yaml.Marshal(map[string]any{"proxies": []map[string]any{proxy}})
		if err != nil {
			t.Fatal(err)
		}
		prepared, _, err := exportedClientProxy(string(clientYAML))
		if err != nil {
			t.Fatal(err)
		}
		check := ConnectionCheck{}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		runClientCheck(ctx, binary, []map[string]any{prepared}, nil, "node-check", &check, []string{target.URL}, isAllowedBinaryPath)
		return check
	}

	withCert := baseProxy()
	withCert["certificate"] = clientCert
	withCert["private-key"] = clientKey
	ok := run(withCert)
	if ok.State != "available" {
		t.Fatalf("mTLS client with certificate failed: %+v logs=%v port=%s", ok, pm.Logs(), strconv.Itoa(port))
	}

	withoutCert := baseProxy()
	none := run(withoutCert)
	if none.State != "unavailable" {
		t.Fatalf("listener requiring mTLS accepted a client without certificate: %+v", none)
	}
}
