package telegram

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Telegram long polling holds getUpdates open for the requested timeout when
// no update arrives. A transport ResponseHeaderTimeout shorter than that poll
// aborts every idle poll.
func TestLongPollSurvivesIdleGetUpdates(t *testing.T) {
	telegramTransportMu.Lock()
	telegramTransports = map[string]*http.Transport{}
	telegramTransportMu.Unlock()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("timeout") != "30" {
			t.Errorf("timeout query = %q", r.URL.Query().Get("timeout"))
		}
		time.Sleep(22 * time.Second)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
	}))
	defer srv.Close()

	client := NewClient("token", []string{"1"}, "", srv.URL)
	started := time.Now()
	updates, _, err := getUpdates(client.longPollHTTPClient(), "token", srv.URL, 0, 30)
	if err != nil {
		t.Fatalf("idle getUpdates failed after %s: %v", time.Since(started).Round(time.Millisecond), err)
	}
	if len(updates) != 0 {
		t.Fatalf("updates = %d, want 0", len(updates))
	}
	if time.Since(started) < 21*time.Second {
		t.Fatalf("server returned too quickly: %s", time.Since(started))
	}
}
