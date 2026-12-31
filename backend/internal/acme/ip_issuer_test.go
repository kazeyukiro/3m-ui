package acme

import (
	"crypto/tls"
	"net"
	"testing"
	"time"
)

func TestIPIssuerCloseCancelsContext(t *testing.T) {
	iss := &ipIssuer{
		ip:     "127.0.0.1",
		http01: &memoryHTTP01{},
		stop:   make(chan struct{}),
	}
	ctx := iss.obtainContext()
	iss.close()
	select {
	case <-ctx.Done():
	case <-time.After(500 * time.Millisecond):
		t.Fatal("ipIssuer.close() did not cancel obtain context")
	}
}

func TestHandleTempALPNConnEnforcesDeadline(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	done := make(chan struct{})
	go func() {
		defer close(done)
		handleTempALPNConn(c2, tlsCfg, 150*time.Millisecond)
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("handleTempALPNConn hung on idle TCP peer without deadline")
	}
}
