package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
)

func TestOAuthLoginRedirectKeepsWebPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	cfg.Server.WebPath = "/secret"
	h := NewHandler(nil, cfg)

	r := gin.New()
	r.GET("/api/v1/auth/oauth/github/callback", h.GithubOAuthCallback)

	req := httptest.NewRequest(http.MethodGet, "http://panel.example:18080/api/v1/auth/oauth/github/callback?code=x&state=y", nil)
	req.Host = "panel.example:18080"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("status %d, want 302", w.Code)
	}
	loc := w.Header().Get("Location")
	want := "http://panel.example:18080/secret/login?oauth_error=invalid+or+expired+state"
	if loc != want {
		t.Fatalf("Location = %q, want %q", loc, want)
	}
}

func TestWithPanelWebPath(t *testing.T) {
	if got := withPanelWebPath("https://panel.example", "/secret"); got != "https://panel.example/secret" {
		t.Fatalf("append: %q", got)
	}
	if got := withPanelWebPath("https://panel.example/secret", "/secret"); got != "https://panel.example/secret" {
		t.Fatalf("already present: %q", got)
	}
	if got := withPanelWebPath("https://panel.example/", ""); got != "https://panel.example" {
		t.Fatalf("empty path: %q", got)
	}
}

func TestOAuthCallbackURIStaysUnprefixed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	cfg.Server.WebPath = "/secret"
	cfg.Server.PublicURL = "https://panel.example"
	h := NewHandler(nil, cfg)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "https://panel.example/secret/api/v1/auth/oauth/github/start", nil)
	got := h.oauthRedirectURI(c)
	if got != "https://panel.example/api/v1/auth/oauth/github/callback" {
		t.Fatalf("callback URI = %q", got)
	}
}
