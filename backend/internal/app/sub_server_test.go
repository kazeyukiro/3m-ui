package app

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
)

func TestPanelAndSubscriptionListenerLifecycle(t *testing.T) {
	db, err := database.InitDB(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	reserve := func() net.Listener {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return ln
	}
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			ln := reserve()
			sub := reserve()
			cfg := &config.Config{}
			cfg.Server.Listen = "127.0.0.1"
			cfg.Server.Port = ln.Addr().(*net.TCPAddr).Port
			cfg.Server.SubPort = sub.Addr().(*net.TCPAddr).Port
			cfg.Server.SubPath = "sub/"
			if srv, err := startSubscriptionServer(db, cfg); err == nil {
				srv.Close()
				t.Fatal("subscription port conflict went undetected")
			}
			client := &http.Client{Timeout: 3 * time.Second}
			var testTLS *httptest.Server
			if scheme == "https" {
				// Reserve the TLS test port before releasing sub, otherwise the
				// OS may hand the freed sub port to httptest and cause servePanel
				// to fail binding its subscription listener.
				testTLS = httptest.NewTLSServer(nil)
				defer testTLS.Close()
				client.Transport = testTLS.Client().Transport
			}
			sub.Close()
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })}
			if testTLS != nil {
				srv.TLSConfig = testTLS.TLS.Clone()
			}
			done := make(chan error, 1)
			go func() { done <- servePanel(srv, ln, db, cfg) }()
			defer srv.Close()
			check := func(url string, status int) {
				t.Helper()
				resp, err := client.Get(url)
				if err != nil {
					t.Fatal(err)
				}
				body, readErr := io.ReadAll(resp.Body)
				resp.Body.Close()
				if readErr != nil || status == 404 && !strings.Contains(string(body), "subscription not found") {
					t.Fatalf("unexpected subscription response %s %v", body, readErr)
				}
				if resp.StatusCode != status {
					t.Fatalf("GET %s: %d", url, resp.StatusCode)
				}
			}
			check(scheme+"://"+ln.Addr().String(), 204)
			for _, p := range []string{"/sub/unknown", "/api/client/sub/unknown", "/api/v1/client/sub/unknown"} {
				check("http://"+sub.Addr().String()+p, 404)
			}
			srv.Close()
			if err := <-done; !errors.Is(err, http.ErrServerClosed) {
				t.Fatalf("shutdown: %v", err)
			}
			again, err := net.Listen("tcp4", sub.Addr().String())
			if err != nil {
				t.Fatalf("subscription listener leaked: %v", err)
			}
			again.Close()
		})
	}
}
