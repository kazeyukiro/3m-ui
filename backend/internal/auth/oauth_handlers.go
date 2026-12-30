package auth

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/safego"
	"github.com/kazeyukiro/3m-ui/backend/internal/telegram"
)

func (h *Handler) publicURL() string {
	if h.cfg != nil {
		return strings.TrimSpace(h.cfg.Server.PublicURL)
	}
	return ""
}

func (h *Handler) requestOrigin(c *gin.Context) string {
	proto := c.GetHeader("X-Forwarded-Proto")
	if proto == "" {
		if c.Request.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	return proto + "://" + host
}

// redirectBase resolves the public origin for OAuth callbacks and login
// redirects. A configured public_url is normalized (scheme / missing port
// inherited from the current request) so legacy domain-only values still
// produce reachable URLs.
func (h *Handler) redirectBase(c *gin.Context) string {
	if raw := h.publicURL(); raw != "" {
		if normalized, err := config.NormalizePublicURL(raw, c.Request); err == nil && normalized != "" {
			return normalized
		}
	}
	return strings.TrimRight(h.requestOrigin(c), "/")
}

func (h *Handler) oauthRedirectURI(c *gin.Context) string {
	// GitHub redirects the browser to this URL. Default installs hide the panel
	// behind server.web_path, and WebPathHandler also accepts this callback
	// without the prefix so a GitHub OAuth App registered as
	// public_url + /api/v1/auth/oauth/github/callback still completes.
	base := h.redirectBase(c)
	return base + "/api/v1/auth/oauth/github/callback"
}

func (h *Handler) panelWebPath() string {
	if h.cfg != nil {
		return config.NormalizeWebPath(h.cfg.Server.WebPath)
	}
	if cur := config.Current(); cur != nil {
		return config.NormalizeWebPath(cur.Server.WebPath)
	}
	return ""
}

// withPanelWebPath appends the hidden panel prefix unless public_url already
// includes it. OAuth login redirects must land on the SPA, and the bare
// /login path returns 404 whenever web_path is set.
func withPanelWebPath(base, webPath string) string {
	base = strings.TrimRight(base, "/")
	wp := config.NormalizeWebPath(webPath)
	if wp == "" || strings.HasSuffix(base, wp) {
		return base
	}
	return base + wp
}

func (h *Handler) frontendLoginURL(c *gin.Context) string {
	base := withPanelWebPath(h.redirectBase(c), h.panelWebPath())
	return base + "/login"
}

func (h *Handler) GithubOAuthPublic(c *gin.Context) {
	s, err := loadGithubOAuthSettings(h.db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, publicGithubOAuth(s))
}

func (h *Handler) GithubOAuthGetSettings(c *gin.Context) {
	s, err := loadGithubOAuthSettings(h.db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// Never echo full secret if you prefer mask — return as-is for admin edit (same as telegram token pattern).
	c.JSON(http.StatusOK, s)
}

func (h *Handler) GithubOAuthPutSettings(c *gin.Context) {
	var s GithubOAuthSettings
	if err := c.ShouldBindJSON(&s); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	s.ClientID = strings.TrimSpace(s.ClientID)
	s.ClientSecret = strings.TrimSpace(s.ClientSecret)
	if s.Enabled && (s.ClientID == "" || s.ClientSecret == "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "client_id and client_secret are required when enabled"})
		return
	}
	if err := saveGithubOAuthSettings(h.db, s); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":       "ok",
		"message":      "GitHub OAuth settings saved",
		"settings":     publicGithubOAuth(s),
		"callback_url": h.oauthRedirectURI(c),
	})
}

func (h *Handler) GithubOAuthStart(c *gin.Context) {
	clientID := clientIdentifier(c)
	if !allowLogin(clientID) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many login attempts; try again later"})
		return
	}
	s, err := loadGithubOAuthSettings(h.db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !s.Enabled || strings.TrimSpace(s.ClientID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "GitHub OAuth is not enabled"})
		return
	}
	state, err := newOAuthState()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create state"})
		return
	}
	redirectURI := h.oauthRedirectURI(c)
	loc := githubAuthorizeURL(s.ClientID, redirectURI, state)
	c.Redirect(http.StatusFound, loc)
}

func (h *Handler) GithubOAuthCallback(c *gin.Context) {
	front := h.frontendLoginURL(c)
	fail := func(msg string) {
		c.Redirect(http.StatusFound, front+"?oauth_error="+url.QueryEscape(msg))
	}

	if e := c.Query("error"); e != "" {
		fail(e + ": " + c.Query("error_description"))
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	state := strings.TrimSpace(c.Query("state"))
	if code == "" || state == "" {
		fail("missing code or state")
		return
	}
	if !consumeOAuthState(state) {
		fail("invalid or expired state")
		return
	}

	s, err := loadGithubOAuthSettings(h.db)
	if err != nil || !s.Enabled {
		fail("oauth not configured")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	redirectURI := h.oauthRedirectURI(c)
	token, err := exchangeGithubCode(ctx, s.ClientID, s.ClientSecret, code, redirectURI)
	if err != nil {
		fail(err.Error())
		return
	}
	gh, err := fetchGithubUser(ctx, token)
	if err != nil {
		fail(err.Error())
		return
	}

	result, err := loginOrLinkGithubUser(h.db, h.secret, gh, s.AllowedLogins)
	if err != nil {
		clientID := clientIdentifier(c)
		safego.Go("telegram login-failed notify", func() { telegram.NotifyLoginFailed(h.db, "github:"+gh.Login, clientID) })
		fail(err.Error())
		return
	}
	clientID := clientIdentifier(c)
	resetLoginLimit(clientID)
	safego.Go("telegram login notify", func() { telegram.NotifyLogin(h.db, result.Username+" (github:"+gh.Login+")", clientID) })

	exchangeCode, err := newOAuthExchange(result.Token, result.Username, result.MustChangePassword)
	if err != nil {
		fail("failed to issue login code")
		return
	}
	q := url.Values{}
	q.Set("oauth_code", exchangeCode)
	c.Redirect(http.StatusFound, front+"?"+q.Encode())
}

// GithubOAuthExchange redeems the single-use code issued by the callback for
// the session token. The callback must not carry the JWT in its redirect URL.
func (h *Handler) GithubOAuthExchange(c *gin.Context) {
	var body struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	code := strings.TrimSpace(body.Code)
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing code"})
		return
	}
	entry, ok := consumeOAuthExchange(code)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired code"})
		return
	}
	SetSessionCookie(c, entry.Token, time.Now().Add(DefaultTokenTTL))
	resp := gin.H{
		"username":             entry.Username,
		"must_change_password": entry.MustChangePassword,
	}
	// Browser clients use the httpOnly cookie; API clients still receive the
	// JWT in the response body.
	if !isWebRequest(c) {
		resp["token"] = entry.Token
	}
	c.JSON(http.StatusOK, resp)
}
