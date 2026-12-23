package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/auth"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/listener"
	"github.com/kazeyukiro/3m-ui/backend/internal/node"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

// TestOneClickNodeEndToEnd drives the real HTTP chain: JWT-protected
// POST /nodes/one-click, then the public subscription URL it returns. It fails
// if the created node does not actually reach the client config.
func TestOneClickNodeEndToEnd(t *testing.T) {
	// The four protocols offered by the beginner presets. Each must produce a
	// subscription that carries the node and its generated credential.
	for _, protocol := range []string{"vless", "hysteria2", "anytls", "shadowquic"} {
		t.Run(protocol, func(t *testing.T) {
			dir := t.TempDir()
			cfg := &config.Config{}
			cfg.Server.Mode = "test"
			cfg.JWT.Secret = "one-click-e2e-secret"
			cfg.Database.Path = dir + "/panel.db"
			cfg.Mihomo.Config = dir + "/config.yaml"
			security.InitCredentialKey("test-secret-key-32bytes-long!!!!")

			db, err := database.InitDB(cfg.Database.Path)
			if err != nil {
				t.Fatal(err)
			}
			hash, err := auth.HashPassword("Test-passw0rd!")
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.User{Username: "admin", PasswordHash: hash, Role: "admin", MustChangePassword: false, SessionVersion: 1}).Error; err != nil {
				t.Fatal(err)
			}
			jwt, _, err := auth.GenerateToken(cfg.JWT.Secret, 1, "admin", "admin", 1, time.Hour)
			if err != nil {
				t.Fatal(err)
			}

			listenerSvc := listener.NewService(db, cfg.Mihomo.Config, nil)
			engine := router.SetupRouterWithDeps(router.Deps{
				Config:   cfg,
				DB:       db,
				Listener: listenerSvc,
				Node:     node.NewService(db, cfg.Mihomo.Config, nil),
				User:     user.NewService(db),
			})

			createReq := httptest.NewRequest(http.MethodPost, "/api/v1/nodes/one-click", strings.NewReader(`{"protocol":"`+protocol+`"}`))
			createReq.Host = "203.0.113.10"
			createReq.Header.Set("Content-Type", "application/json")
			createReq.Header.Set("Authorization", "Bearer "+jwt)
			createRec := httptest.NewRecorder()
			engine.ServeHTTP(createRec, createReq)
			if createRec.Code != http.StatusCreated {
				t.Fatalf("create status=%d body=%s", createRec.Code, createRec.Body.String())
			}

			var created struct {
				Listener     models.Listener   `json:"listener"`
				Username     string            `json:"username"`
				Password     string            `json:"password"`
				UUID         string            `json:"uuid"`
				Subscription string            `json:"subscription"`
				Links        map[string]string `json:"links"`
			}
			if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
				t.Fatal(err)
			}
			if created.Listener.ID == 0 || !created.Listener.Enabled {
				t.Fatalf("node not created: %#v", created.Listener)
			}
			if created.Listener.Protocol != protocol {
				t.Fatalf("protocol=%q want %q", created.Listener.Protocol, protocol)
			}
			if created.Username == "" || created.UUID == "" || created.Password == "" {
				t.Fatalf("account secrets missing: %#v", created)
			}
			if len(created.Links) != 8 || created.Links["shadowrocket"] == "" {
				t.Fatalf("expected 8 client links including shadowrocket, got %v", created.Links)
			}

			sub, err := url.Parse(created.Subscription)
			if err != nil {
				t.Fatal(err)
			}
			subReq := httptest.NewRequest(http.MethodGet, sub.RequestURI(), nil)
			subReq.Host = sub.Host
			subRec := httptest.NewRecorder()
			engine.ServeHTTP(subRec, subReq)
			if subRec.Code != http.StatusOK {
				t.Fatalf("subscription status=%d body=%s", subRec.Code, subRec.Body.String())
			}
			body := subRec.Body.String()
			if !strings.Contains(body, created.Listener.Name) {
				t.Fatalf("subscription does not contain node %q:\n%s", created.Listener.Name, body)
			}
			// UUID-based protocols carry the UUID; the password-based ones
			// (Hysteria 2, AnyTLS, ShadowQUIC) carry the generated password.
			credential := created.UUID
			if protocol != "vless" {
				credential = created.Password
			}
			if !strings.Contains(body, credential) {
				t.Fatalf("subscription does not contain the generated credential:\n%s", body)
			}

			// Loon export of the same account: every preset except ShadowQUIC
			// has a documented Loon policy line; ShadowQUIC must degrade to a
			// named skip comment, not an "unparsable share link" warning.
			loonReq := httptest.NewRequest(http.MethodGet, sub.Path+"?target=loon", nil)
			loonReq.Host = sub.Host
			loonRec := httptest.NewRecorder()
			engine.ServeHTTP(loonRec, loonReq)
			if loonRec.Code != http.StatusOK {
				t.Fatalf("loon subscription status=%d body=%s", loonRec.Code, loonRec.Body.String())
			}
			loon := loonRec.Body.String()
			if strings.Contains(loon, "unparsable share link") {
				t.Fatalf("loon subscription reports an unparsable node:\n%s", loon)
			}
			if protocol == "shadowquic" {
				if !strings.Contains(loon, "Loon 暂不支持 ShadowQUIC 协议") {
					t.Fatalf("loon subscription must name the ShadowQUIC skip:\n%s", loon)
				}
			} else if !strings.Contains(loon, created.Listener.Name) {
				t.Fatalf("loon subscription is missing node %q:\n%s", created.Listener.Name, loon)
			}
		})
	}
}
