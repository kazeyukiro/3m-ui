package router_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/listener"
	"github.com/kazeyukiro/3m-ui/backend/internal/node"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func TestSetupRouterWithListenerAndNodeServices(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret-for-router-registration"
	cfg.Database.Path = "/tmp/3m-ui-route-registration-test.db"
	cfg.Mihomo.Config = "/tmp/3m-ui-route-registration-test.yaml"

	listenerSvc := listener.NewService(nil, cfg.Mihomo.Config, nil)
	nodeSvc := node.NewService(nil, cfg.Mihomo.Config, nil)

	// This used to panic because both services registered the same CRUD paths
	// on /api/v1/nodes and /api/v1/listeners. The router must now register
	// shared CRUD once and only the node-specific routes from node.Service.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("router registration panicked: %v", r)
		}
	}()

	engine := router.SetupRouterWithDeps(router.Deps{
		Config:   cfg,
		Listener: listenerSvc,
		Node:     nodeSvc,
	})
	for _, path := range []string{"/api/v1/listeners/reality/scan", "/api/v1/nodes/reality/scan"} {
		registered := false
		for _, route := range engine.Routes() {
			if route.Method == http.MethodPost && route.Path == path {
				registered = true
			}
		}
		if !registered {
			t.Fatalf("scan route missing: %s", path)
		}
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, httptest.NewRequest(http.MethodPost, path, nil))
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated scan status: %d", res.Code)
		}
	}

}

func TestOneClickNodeRouteRequiresAuthentication(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret-for-one-click-route"
	cfg.Database.Path = "/tmp/3m-ui-one-click-route-test.db"
	cfg.Mihomo.Config = "/tmp/3m-ui-one-click-route-test.yaml"

	r := router.SetupRouterWithDeps(router.Deps{
		Config:   cfg,
		Listener: listener.NewService(nil, cfg.Mihomo.Config, nil),
		Node:     node.NewService(nil, cfg.Mihomo.Config, nil),
		User:     user.NewService(nil),
	})
	registered := false
	for _, route := range r.Routes() {
		if route.Method == http.MethodPost && route.Path == "/api/v1/nodes/one-click" {
			registered = true
			break
		}
	}
	if !registered {
		t.Fatal("one-click route is not registered")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/one-click", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated one-click status: %d", w.Code)
	}
}

func TestServerOutboundRoutesRequireAuthentication(t *testing.T) {
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-outbound-route-secret"
	r := router.SetupRouterWithDeps(router.Deps{Config: cfg})
	for _, endpoint := range []struct{ method, path string }{
		{"GET", "/api/v1/config/server-outbounds"},
		{"POST", "/api/v1/config/server-outbounds"},
		{"PUT", "/api/v1/config/server-outbounds?name=edge"},
		{"DELETE", "/api/v1/config/server-outbounds?name=edge"},
		{"POST", "/api/v1/config/server-outbounds/enabled"},
		{"POST", "/api/v1/config/server-outbounds/connection-check?name=edge"},
		{"PATCH", "/api/v1/config/server-routing"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(endpoint.method, endpoint.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: unauthenticated status %d", endpoint.method, endpoint.path, w.Code)
		}
	}
}

func TestSubscriptionPathAliasesAreUnique(t *testing.T) {
	for _, prefix := range []string{"", "/sub", "sub/", "/api/client/sub", "/api/v1/client/sub/", "custom/links/"} {
		cfg := &config.Config{}
		cfg.Server.SubPath = prefix
		cfg.Server.Mode = "test"
		if err := config.ValidateSubPath(cfg.Server); err != nil {
			t.Fatal(err)
		}
		r := router.SetupRouterWithDeps(router.Deps{Config: cfg})
		for _, suffix := range []string{"/:token", "/:token/", "/:token/traffic/history", "/:token/traffic/history/"} {
			want := config.SubscriptionBasePath(cfg) + suffix
			count := 0
			for _, route := range r.Routes() {
				if route.Method == "GET" && route.Path == want {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("sub_path=%q: got %d registrations of %s", prefix, count, want)
			}
		}
	}
	for _, prefix := range []string{"/clash", "/api/v1", "/api/v1/users", "/sub/download", "/foo/:id", "/test/*x", "/x/../sub", "/secret/links"} {
		if config.ValidateSubPath(config.ServerConfig{SubPath: prefix, WebPath: "/secret"}) == nil {
			t.Errorf("accepted conflicting sub_path %q", prefix)
		}
	}
}
