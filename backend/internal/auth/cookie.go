package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// SessionCookieName is the httpOnly cookie that carries the admin session
	// JWT for browser clients. Storing the token here instead of sessionStorage
	// keeps it out of reach of injected JavaScript.
	SessionCookieName = "3m_ui_session"
	// WebClientHeader marks requests made by the bundled SPA. The value is used
	// both to omit the JWT from login responses for browsers and as a cheap
	// CSRF guard for cookie-authenticated state-changing requests.
	WebClientHeader = "X-3m-UI-Client"
	// WebClientValue is the expected value of WebClientHeader.
	WebClientValue = "web"
)

// isWebRequest reports whether the request comes from the bundled SPA rather
// than an API client such as the cluster federation or a curl script.
func isWebRequest(c *gin.Context) bool {
	return strings.EqualFold(strings.TrimSpace(c.GetHeader(WebClientHeader)), WebClientValue)
}

func requestIsHTTPS(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	xf := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
	if i := strings.IndexByte(xf, ','); i >= 0 {
		xf = xf[:i]
	}
	return strings.EqualFold(strings.TrimSpace(xf), "https")
}

// SetSessionCookie writes the session JWT as an httpOnly, SameSite=Lax cookie.
// SameSite=Lax is sent on top-level navigation (so bookmarks/links work) but
// not on cross-site POSTs; unsafe methods additionally require the web client
// header in RequireAuth.
func SetSessionCookie(c *gin.Context, token string, expiresAt time.Time) {
	if c == nil || token == "" {
		return
	}
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookieName, token, maxAge, "/", "", requestIsHTTPS(c), true)
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie(c *gin.Context) {
	if c == nil {
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookieName, "", -1, "/", "", requestIsHTTPS(c), true)
}

// RequestToken extracts the session JWT from the Authorization header or, for
// browser sessions, from the httpOnly cookie. It also reports whether the token
// came from the cookie so callers can apply CSRF checks to cookie auth only.
func RequestToken(c *gin.Context) (token string, fromCookie bool) {
	if c == nil {
		return "", false
	}
	if headerToken := TokenFromRequest(c.GetHeader("Authorization")); headerToken != "" {
		return headerToken, false
	}
	if cookieToken, err := c.Cookie(SessionCookieName); err == nil {
		cookieToken = strings.TrimSpace(cookieToken)
		if cookieToken != "" {
			return cookieToken, true
		}
	}
	return "", false
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}
