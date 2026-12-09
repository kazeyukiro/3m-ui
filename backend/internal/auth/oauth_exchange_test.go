package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestOAuthExchangeIsSingleUse(t *testing.T) {
	code, err := newOAuthExchange("jwt-token-value", "alice", true)
	if err != nil {
		t.Fatalf("newOAuthExchange: %v", err)
	}
	if len(code) < 32 {
		t.Fatalf("exchange code too short: %q", code)
	}

	entry, ok := consumeOAuthExchange(code)
	if !ok {
		t.Fatal("first redemption failed")
	}
	if entry.Token != "jwt-token-value" || entry.Username != "alice" || !entry.MustChangePassword {
		t.Fatalf("entry mismatch: %+v", entry)
	}

	// The same code must never work twice, otherwise a leaked URL still grants
	// a session.
	if _, ok := consumeOAuthExchange(code); ok {
		t.Fatal("exchange code was accepted twice")
	}
	if _, ok := consumeOAuthExchange("not-a-real-code"); ok {
		t.Fatal("unknown code accepted")
	}
}

func TestOAuthExchangeExpires(t *testing.T) {
	code, err := newOAuthExchange("jwt", "bob", false)
	if err != nil {
		t.Fatalf("newOAuthExchange: %v", err)
	}
	oauthExchangesMu.Lock()
	e := oauthExchanges[code]
	e.Created = time.Now().Add(-2 * oauthExchangeTTL)
	oauthExchanges[code] = e
	oauthExchangesMu.Unlock()

	if _, ok := consumeOAuthExchange(code); ok {
		t.Fatal("expired exchange code accepted")
	}
}

// The callback hands the SPA a code, and the SPA POSTs it here. Verify the
// handler contract end to end (routing aside): 200 + token on first use,
// 401 on replay, 400 on an empty body.
func TestGithubOAuthExchangeHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{}
	r := gin.New()
	r.POST("/exchange", h.GithubOAuthExchange)

	code, err := newOAuthExchange("jwt-abc", "carol", false)
	if err != nil {
		t.Fatalf("newOAuthExchange: %v", err)
	}

	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/exchange", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	w := post(`{"code":"` + code + `"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var got map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["token"] != "jwt-abc" || got["username"] != "carol" {
		t.Fatalf("unexpected payload: %v", got)
	}

	if w := post(`{"code":"` + code + `"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("replay status = %d, want 401", w.Code)
	}
	if w := post(`{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty body status = %d, want 400", w.Code)
	}
}
