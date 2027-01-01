package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
	"gopkg.in/yaml.v3"
)

func TestShadowrocketNaiveQUICByListenerNetwork(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-shadowrocket-naive-quic"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	security.InitCredentialKey("test-shadowrocket-naive-quic-credential-key")
	encPass, err := security.Encrypt("pass-123")
	if err != nil {
		t.Fatalf("encrypt password: %v", err)
	}

	cert := "-----BEGIN CERTIFICATE----- MIIB -----END CERTIFICATE-----"
	listeners := []models.Listener{
		{Name: "naive-tcp", Protocol: "naive", BindAddress: "0.0.0.0", Port: "11446", Enabled: true, PublicHost: "tcp.example.com",
			Config: `{"network":["tcp"],"certificate":"` + cert + `","users":{"nuser":"pass-123"}}`},
		{Name: "naive-udp", Protocol: "naive", BindAddress: "0.0.0.0", Port: "11447", Enabled: true, PublicHost: "udp.example.com",
			Config: `{"network":["udp"],"certificate":"` + cert + `","users":{"nuser":"pass-123"}}`},
		{Name: "naive-both", Protocol: "naive", BindAddress: "0.0.0.0", Port: "11448", Enabled: true, PublicHost: "both.example.com",
			Config: `{"network":["tcp","udp"],"certificate":"` + cert + `","users":{"nuser":"pass-123"}}`},
	}
	for i := range listeners {
		if err := db.Create(&listeners[i]).Error; err != nil {
			t.Fatalf("create listener %s: %v", listeners[i].Name, err)
		}
	}
	pu := models.ProxyUser{
		Username: "nuser", UUID: "55555555-5555-5555-5555-555555555555",
		SubToken: "naive-quic-user-token", PasswordEncrypted: encPass, Enabled: true,
	}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	for _, l := range listeners {
		if err := db.Create(&models.ListenerUser{ListenerID: l.ID, ProxyUserID: pu.ID}).Error; err != nil {
			t.Fatalf("bind %s: %v", l.Name, err)
		}
	}
	r := router.SetupRouterWithDeps(router.Deps{
		DB: db, Config: cfg, Mihomo: mihomo.NewService(cfg), System: system.NewService(), Traffic: traffic.NewService(),
	})

	get := func(target string) []map[string]interface{} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/client/sub/"+pu.SubToken+"?target="+target, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("target %s status %d body %s", target, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "_shadowrocket-naive-quic") {
			t.Fatalf("internal mark leaked in target %s:\n%s", target, w.Body.String())
		}
		var doc struct {
			Proxies []map[string]interface{} `yaml:"proxies"`
		}
		if err := yaml.Unmarshal(w.Body.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal %s: %v\n%s", target, err, w.Body.String())
		}
		return doc.Proxies
	}
	byName := func(proxies []map[string]interface{}) map[string]map[string]interface{} {
		out := map[string]map[string]interface{}{}
		for _, p := range proxies {
			name, _ := p["name"].(string)
			out[name] = p
		}
		return out
	}

	sr := byName(get("shadowrocket"))
	check := func(name, wantProto string, wantQUIC bool) {
		p := sr[name]
		if p == nil {
			t.Fatalf("missing %s in shadowrocket output: %#v", name, sr)
		}
		got, _ := p["protocol"].(string)
		if got != wantProto {
			t.Fatalf("%s protocol=%q want %q (%#v)", name, got, wantProto, p)
		}
		q, has := p["quic"]
		if wantQUIC {
			b, ok := q.(bool)
			if !ok || !b {
				t.Fatalf("%s quic=%#v want true (%#v)", name, q, p)
			}
		} else if has {
			t.Fatalf("%s unexpected quic=%#v", name, q)
		}
	}
	check("naive-tcp", "", false)
	check("naive-udp", "quic", true)
	check("naive-both", "quic", true)

	mihomo := byName(get("mihomo"))
	for _, name := range []string{"naive-tcp", "naive-both"} {
		p := mihomo[name]
		if p == nil {
			t.Fatalf("missing %s in mihomo output", name)
		}
		if _, ok := p["protocol"]; ok {
			t.Fatalf("mihomo %s should omit protocol: %#v", name, p)
		}
		if _, ok := p["quic"]; ok {
			t.Fatalf("mihomo %s should not gain quic: %#v", name, p)
		}
	}
	udp := mihomo["naive-udp"]
	if udp == nil || udp["protocol"] != "quic" {
		t.Fatalf("mihomo udp-only should keep protocol quic: %#v", udp)
	}
	if _, ok := udp["quic"]; ok {
		t.Fatalf("mihomo udp-only should not gain quic bool: %#v", udp)
	}
}
