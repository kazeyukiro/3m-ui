package netutil

import (
	"net/http"
	"testing"
	"time"
)

func TestNewSafeHTTPClientSetsTransportBounds(t *testing.T) {
	c := NewSafeHTTPClient(8 * time.Second)
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("expected *http.Transport, got %T", c.Transport)
	}
	if tr.IdleConnTimeout <= 0 {
		t.Fatalf("IdleConnTimeout = %v, want > 0", tr.IdleConnTimeout)
	}
	if tr.TLSHandshakeTimeout <= 0 {
		t.Fatalf("TLSHandshakeTimeout = %v, want > 0", tr.TLSHandshakeTimeout)
	}
	if tr.MaxIdleConns <= 0 {
		t.Fatalf("MaxIdleConns = %d, want > 0", tr.MaxIdleConns)
	}
	if tr.MaxIdleConnsPerHost <= 0 {
		t.Fatalf("MaxIdleConnsPerHost = %d, want > 0", tr.MaxIdleConnsPerHost)
	}
}
