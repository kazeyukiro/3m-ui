package app

import (
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
)

type panicListener struct{}

func (panicListener) Accept() (net.Conn, error) { panic("boom accept") }
func (panicListener) Close() error              { return nil }
func (panicListener) Addr() net.Addr            { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345} }

func TestServePanelReportsPanicInsteadOfHanging(t *testing.T) {
	srv := &http.Server{}
	cfg := &config.Config{}

	done := make(chan error, 1)
	go func() {
		done <- servePanel(srv, panicListener{}, nil, cfg)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected non-nil error on server panic, got nil")
		}
		if !strings.Contains(err.Error(), "boom accept") {
			t.Fatalf("expected panic message in error, got: %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("servePanel hung after panic in Serve")
	}
}
