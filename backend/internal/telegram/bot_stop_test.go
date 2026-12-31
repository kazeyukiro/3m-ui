package telegram

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestBotStopCancelsInFlightLongPoll(t *testing.T) {
	db := newTelegramTestDB(t)

	inGetUpdates := make(chan struct{}, 1)
	var getUpdatesHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bottest-token/deleteWebhook":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		case "/bottest-token/getUpdates":
			if getUpdatesHits.Add(1) == 1 {
				select {
				case inGetUpdates <- struct{}{}:
				default:
				}
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if err := SaveSettings(db, Settings{
		Enabled:   true,
		BotToken:  "test-token",
		ChatIDs:   []string{"123456"},
		APIServer: srv.URL,
	}); err != nil {
		t.Fatal(err)
	}

	bot := NewBot(db, nil, nil)
	bot.Start()

	select {
	case <-inGetUpdates:
	case <-time.After(3 * time.Second):
		bot.Stop()
		t.Fatal("bot did not issue getUpdates within 3s")
	}

	started := time.Now()
	bot.Stop()
	elapsed := time.Since(started)
	t.Logf("Bot.Stop() during in-flight getUpdates took %s", elapsed.Round(time.Millisecond))
	if elapsed > 500*time.Millisecond {
		t.Fatalf("Bot.Stop() blocked for %s during in-flight getUpdates, want < 500ms", elapsed.Round(time.Millisecond))
	}
}

func TestBotStopCancelsInFlightDeleteWebhook(t *testing.T) {
	db := newTelegramTestDB(t)

	inDeleteWebhook := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bottest-token/deleteWebhook" {
			select {
			case inDeleteWebhook <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	if err := SaveSettings(db, Settings{
		Enabled:   true,
		BotToken:  "test-token",
		ChatIDs:   []string{"123456"},
		APIServer: srv.URL,
	}); err != nil {
		t.Fatal(err)
	}

	bot := NewBot(db, nil, nil)
	bot.Start()

	select {
	case <-inDeleteWebhook:
	case <-time.After(3 * time.Second):
		bot.Stop()
		t.Fatal("bot did not issue deleteWebhook within 3s")
	}

	started := time.Now()
	bot.Stop()
	elapsed := time.Since(started)
	t.Logf("Bot.Stop() during in-flight deleteWebhook took %s", elapsed.Round(time.Millisecond))
	if elapsed > 500*time.Millisecond {
		t.Fatalf("Bot.Stop() blocked for %s during in-flight deleteWebhook, want < 500ms", elapsed.Round(time.Millisecond))
	}
}
