package certutil

import "time"

// CertInfo describes the first X.509 certificate in a PEM block. Fields are
// derived from the parsed certificate only — never inferred from heuristics.
type CertInfo struct {
	Valid           bool     `json:"valid"`
	PanelSelfSigned bool     `json:"panel_self_signed"`
	SelfSigned      bool     `json:"self_signed"`
	CommonName      string   `json:"common_name"`
	DNSNames        []string `json:"dns_names"`
	IPAddresses     []string `json:"ip_addresses"`
	NotBefore       string   `json:"not_before"`
	NotAfter        string   `json:"not_after"`
	ValidityDays    int      `json:"validity_days"`
	Error           string   `json:"error,omitempty"`
}

// InspectCertPEM parses a certificate PEM and returns its real X.509 identity.
// An empty or unparseable PEM returns Valid=false with an Error message.
func InspectCertPEM(certPEM string) CertInfo {
	cert := firstCertificate(certPEM)
	if cert == nil {
		return CertInfo{Valid: false, Error: "no valid certificate found in PEM"}
	}
	ips := make([]string, 0, len(cert.IPAddresses))
	for _, ip := range cert.IPAddresses {
		if ip != nil {
			ips = append(ips, ip.String())
		}
	}
	dns := append([]string(nil), cert.DNSNames...)
	return CertInfo{
		Valid:           true,
		PanelSelfSigned: IsPanelSelfSignedPEM(certPEM),
		SelfSigned:      isSelfSignedCert(cert),
		CommonName:      cert.Subject.CommonName,
		DNSNames:        dns,
		IPAddresses:     ips,
		NotBefore:       cert.NotBefore.UTC().Format(time.RFC3339),
		NotAfter:        cert.NotAfter.UTC().Format(time.RFC3339),
		ValidityDays:    int(cert.NotAfter.Sub(cert.NotBefore).Hours() / 24),
	}
}
