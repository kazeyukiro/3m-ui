package auth

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/totp"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupCookieAuthTest(t *testing.T) (*gorm.DB, *models.User, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// SQLite ":memory:" creates a separate database per connection. Pin the
	// pool to one connection so a later request cannot land on a fresh empty
	// database and fail with "no such table: users" under CI load.
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	hash, err := HashPassword("old-password-123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	user := &models.User{
		Username:       "admin",
		PasswordHash:   hash,
		Role:           "admin",
		SessionVersion: 1,
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return db, user, "cookie-test-jwt-secret-32-bytes-long!!"
}

func TestRequireAuthAcceptsCookieAndRequiresClientHeaderForWrites(t *testing.T) {
	db, user, secret := setupCookieAuthTest(t)
	token, _, err := GenerateToken(secret, user.ID, user.Username, user.Role, user.SessionVersion, time.Hour)
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	r := gin.New()
	prot := r.Group("/api/v1")
	prot.Use(RequireAuth(db, secret))
	prot.GET("/read", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	prot.POST("/write", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	do := func(method, path string, headers map[string]string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	session := &http.Cookie{Name: SessionCookieName, Value: token}
	if w := do(http.MethodGet, "/api/v1/read", nil, session); w.Code != http.StatusOK {
		t.Fatalf("cookie GET status = %d, body=%s", w.Code, w.Body.String())
	}
	if w := do(http.MethodPost, "/api/v1/write", nil, session); w.Code != http.StatusForbidden {
		t.Fatalf("cookie POST without client header status = %d, want 403", w.Code)
	}
	if w := do(http.MethodPost, "/api/v1/write", map[string]string{WebClientHeader: WebClientValue}, session); w.Code != http.StatusOK {
		t.Fatalf("cookie POST with client header status = %d, body=%s", w.Code, w.Body.String())
	}
	// Bearer tokens are not attached by browsers automatically, so API clients
	// do not need the CSRF header.
	if w := do(http.MethodPost, "/api/v1/write", map[string]string{"Authorization": "Bearer " + token}, nil); w.Code != http.StatusOK {
		t.Fatalf("bearer POST status = %d, body=%s", w.Code, w.Body.String())
	}
}

func TestLoginUsesHttpOnlyCookieForWebClients(t *testing.T) {
	db, _, secret := setupCookieAuthTest(t)
	h := NewHandler(db, nil)
	h.secret = secret
	r := gin.New()
	h.RegisterRoutes(r.Group("/api/v1/auth"))

	postLogin := func(web bool) *httptest.ResponseRecorder {
		body := []byte(`{"username":"admin","password":"old-password-123"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if web {
			req.Header.Set(WebClientHeader, WebClientValue)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	webResp := postLogin(true)
	if webResp.Code != http.StatusOK {
		t.Fatalf("web login status = %d body=%s", webResp.Code, webResp.Body.String())
	}
	var webBody map[string]interface{}
	if err := json.Unmarshal(webResp.Body.Bytes(), &webBody); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, hasToken := webBody["token"]; hasToken {
		t.Fatalf("web login response must not include the JWT: %v", webBody)
	}
	var sessionCookie *http.Cookie
	for _, ck := range webResp.Result().Cookies() {
		if ck.Name == SessionCookieName {
			sessionCookie = ck
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatal("web login did not set session cookie")
	}
	if !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags: HttpOnly=%v SameSite=%v", sessionCookie.HttpOnly, sessionCookie.SameSite)
	}
	if _, err := ParseToken(secret, sessionCookie.Value); err != nil {
		t.Fatalf("cookie token invalid: %v", err)
	}

	apiResp := postLogin(false)
	if apiResp.Code != http.StatusOK {
		t.Fatalf("api login status = %d", apiResp.Code)
	}
	var apiBody map[string]interface{}
	if err := json.Unmarshal(apiResp.Body.Bytes(), &apiBody); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if tok, _ := apiBody["token"].(string); tok == "" {
		t.Fatalf("non-web login must still return token for API clients: %v", apiBody)
	}
}

func TestLogoutClearsCookie(t *testing.T) {
	db, _, secret := setupCookieAuthTest(t)
	h := NewHandler(db, nil)
	h.secret = secret
	r := gin.New()
	h.RegisterRoutes(r.Group("/api/v1/auth"))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("logout status = %d", w.Code)
	}
	var cleared *http.Cookie
	for _, ck := range w.Result().Cookies() {
		if ck.Name == SessionCookieName {
			cleared = ck
		}
	}
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("logout did not expire the session cookie: %+v", cleared)
	}
}

func currentTOTPCode(t *testing.T, secret string) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		t.Fatalf("decode totp secret: %v", err)
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

func TestTOTPEnableAndDisableRotateSessionVersion(t *testing.T) {
	db, user, secret := setupCookieAuthTest(t)
	sec, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(user).Updates(map[string]any{"totp_secret": sec, "totp_enabled": false}).Error; err != nil {
		t.Fatal(err)
	}

	h := NewHandler(db, nil)
	h.secret = secret
	r := gin.New()
	h.RegisterRoutes(r.Group("/api/v1/auth"))

	oldToken, _, err := GenerateToken(secret, user.ID, user.Username, user.Role, user.SessionVersion, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	call := func(path, body, cookieToken string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(WebClientHeader, WebClientValue)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: cookieToken})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	cookieFrom := func(w *httptest.ResponseRecorder) *http.Cookie {
		for _, ck := range w.Result().Cookies() {
			if ck.Name == SessionCookieName {
				return ck
			}
		}
		return nil
	}

	w := call("/api/v1/auth/totp/enable", `{"code":"`+currentTOTPCode(t, sec)+`"}`, oldToken)
	if w.Code != http.StatusOK {
		t.Fatalf("totp enable status = %d body=%s", w.Code, w.Body.String())
	}
	var updated models.User
	if err := db.First(&updated, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.SessionVersion != user.SessionVersion+1 {
		t.Fatalf("enable did not bump session_version: got %d", updated.SessionVersion)
	}

	// Old token must be rejected because its session_version is stale.
	r2 := gin.New()
	r2.Use(RequireAuth(db, secret))
	r2.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+oldToken)
	wOld := httptest.NewRecorder()
	r2.ServeHTTP(wOld, req)
	if wOld.Code != http.StatusUnauthorized {
		t.Fatalf("old token still accepted after TOTP enable: %d", wOld.Code)
	}

	// Enable must return a fresh cookie bound to the new session version and
	// hide the token from the web response body.
	newCookie := cookieFrom(w)
	if newCookie == nil {
		t.Fatal("totp enable did not set refreshed session cookie")
	}
	claims, err := ParseToken(secret, newCookie.Value)
	if err != nil || claims.SessionVersion != updated.SessionVersion {
		t.Fatalf("refreshed cookie claims: %+v err=%v", claims, err)
	}
	var enableBody map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &enableBody)
	if _, has := enableBody["token"]; has {
		t.Fatalf("web totp enable response leaked token: %v", enableBody)
	}

	// Disabling with the refreshed cookie must rotate again.
	w2 := call("/api/v1/auth/totp/disable", `{"password":"old-password-123","code":"`+currentTOTPCode(t, sec)+`"}`, newCookie.Value)
	if w2.Code != http.StatusOK {
		t.Fatalf("totp disable status = %d body=%s", w2.Code, w2.Body.String())
	}
	var disabled models.User
	if err := db.First(&disabled, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if disabled.SessionVersion != updated.SessionVersion+1 || disabled.TOTPEnabled {
		t.Fatalf("disable did not rotate/clear totp: %+v", disabled)
	}
	if cookieFrom(w2) == nil {
		t.Fatal("totp disable did not set refreshed session cookie")
	}
}
