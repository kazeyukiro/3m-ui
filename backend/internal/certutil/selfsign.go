package certutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"regexp"
	"strings"
	"time"
)

// SelfSignedValidity is how long panel-generated server certs remain valid.
// Keep it at one year: Chromium-based clients (e.g. naive proxy via Cronet,
// used by mihomo/sing-box) reject server certificates valid for more than
// 398 days with "cert validity too long". A 365-day cert stays within that
// limit while still avoiding overly frequent rotation.
const SelfSignedValidity = 365 * 24 * time.Hour

// MaxSelfSignedValidityDays is the upper bound for custom self-signed certs.
// Chromium/Cronet (naive proxy) rejects certificates valid for >398 days.
const MaxSelfSignedValidityDays = 398

var dnsLabelRe = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

// ValidCertHost reports whether h is a valid DNS name or IP literal (optional host:port
// and IPv6 brackets are accepted). Wildcards are rejected to avoid ambiguous SANs.
func ValidCertHost(h string) bool {
	h = strings.TrimSpace(h)
	if h == "" {
		return false
	}
	h = strings.Trim(h, "[]")
	if ip := net.ParseIP(h); ip != nil {
		return true
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = strings.Trim(host, "[]")
		if ip := net.ParseIP(h); ip != nil {
			return true
		}
	}
	if len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(h, "."), ".") {
		if !dnsLabelRe.MatchString(label) {
			return false
		}
	}
	return true
}

// GenerateSelfSigned creates a panel-tagged ECDSA P-256 self-signed certificate.
// primary is used as CN (default localhost). extraHosts may include DNS names
// and IP addresses (e.g. SNI, PublicHost, listen IP).
func GenerateSelfSigned(primary string, extraHosts ...string) (certPEM, keyPEM string, err error) {
	return GenerateSelfSignedWithValidity(primary, SelfSignedValidity, extraHosts...)
}

// GenerateSelfSignedWithValidity creates a panel-tagged self-signed certificate
// with a caller-specified validity. Validity must be between 1 hour and 398 days
// so Chromium-based naive clients do not reject it as "cert validity too long".
// Invalid hosts are rejected explicitly rather than silently dropped.
func GenerateSelfSignedWithValidity(primary string, validity time.Duration, extraHosts ...string) (certPEM, keyPEM string, err error) {
	if validity < time.Hour || validity > MaxSelfSignedValidityDays*24*time.Hour {
		return "", "", fmt.Errorf("certificate validity must be between 1 hour and %d days", MaxSelfSignedValidityDays)
	}
	primary = strings.TrimSpace(primary)
	if primary == "" {
		primary = "localhost"
	}
	if !ValidCertHost(primary) {
		return "", "", fmt.Errorf("invalid certificate host %q", primary)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("generate key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", fmt.Errorf("serial: %w", err)
	}

	dns := map[string]struct{}{}
	ips := map[string]struct{}{}
	addHost := func(h string) error {
		h = strings.TrimSpace(h)
		if h == "" {
			return nil
		}
		if !ValidCertHost(h) {
			return fmt.Errorf("invalid certificate host %q", h)
		}
		// strip brackets from IPv6 literals
		h = strings.Trim(h, "[]")
		if ip := net.ParseIP(h); ip != nil {
			ips[ip.String()] = struct{}{}
			return nil
		}
		// host:port → host
		if host, _, err := net.SplitHostPort(h); err == nil {
			h = host
		}
		h = strings.Trim(h, "[]")
		if ip := net.ParseIP(h); ip != nil {
			ips[ip.String()] = struct{}{}
			return nil
		}
		dns[strings.ToLower(strings.TrimSuffix(h, "."))] = struct{}{}
		return nil
	}
	if err := addHost(primary); err != nil {
		return "", "", err
	}
	if err := addHost("localhost"); err != nil {
		return "", "", err
	}
	for _, h := range extraHosts {
		if err := addHost(h); err != nil {
			return "", "", err
		}
	}

	dnsNames := make([]string, 0, len(dns))
	for d := range dns {
		dnsNames = append(dnsNames, d)
	}
	ipList := make([]net.IP, 0, len(ips))
	for s := range ips {
		if ip := net.ParseIP(s); ip != nil {
			ipList = append(ipList, ip)
		}
	}

	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   primary,
			Organization: []string{PanelSelfSignedOrg},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
		IPAddresses:           ipList,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return "", "", fmt.Errorf("create cert: %w", err)
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", fmt.Errorf("marshal key: %w", err)
	}
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}))
	return certPEM, keyPEM, nil
}

// HostHintsFromConfig extracts SNI / server-names for SAN inclusion.
func HostHintsFromConfig(cfg map[string]interface{}) []string {
	if cfg == nil {
		return nil
	}
	var out []string
	if s, _ := cfg["sni"].(string); strings.TrimSpace(s) != "" {
		out = append(out, strings.TrimSpace(s))
	}
	if s, _ := cfg["servername"].(string); strings.TrimSpace(s) != "" {
		out = append(out, strings.TrimSpace(s))
	}
	switch v := cfg["server-names"].(type) {
	case []interface{}:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		for _, s := range v {
			if strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}
