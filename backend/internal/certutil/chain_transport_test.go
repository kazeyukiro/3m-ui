package certutil

import "testing"

func TestNewAIATransportDisablesKeepAlivesAndSetsTLSTimeout(t *testing.T) {
	tr := newAIATransport()
	if !tr.DisableKeepAlives {
		t.Fatal("AIA transport should set DisableKeepAlives=true")
	}
	if tr.TLSHandshakeTimeout <= 0 {
		t.Fatalf("AIA transport TLSHandshakeTimeout = %v, want > 0", tr.TLSHandshakeTimeout)
	}
}
