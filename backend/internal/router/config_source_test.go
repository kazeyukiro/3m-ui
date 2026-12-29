package router

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	mihomoConfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"gopkg.in/yaml.v3"
)

func TestConfigSourcesAfterApplyAndRollback(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Mihomo.Config = filepath.Join(dir, "config.yaml")
	cfg.Mihomo.Binary = filepath.Join(dir, "test-core")
	t.Cleanup(mihomo.AllowBinaryPathPrefixForTesting(dir))
	if err := os.WriteFile(cfg.Mihomo.Binary, []byte("#!/bin/sh\nif [ \"$1\" = -t ]; then exit 0; fi\nexec sleep 60\n"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := database.InitDB(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	core := mihomo.NewService(cfg)
	t.Cleanup(func() { _ = core.StopMihomo() })
	r := gin.New()
	registerConfigRoutes(r.Group("/api/v1"), Deps{DB: db, Mihomo: core}, cfg)
	request := func(method, endpoint, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/config"+endpoint, bytes.NewBufferString(body)))
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, endpoint, w.Code, w.Body.String())
		}
		var result struct{ Config string }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Config
	}
	request("GET", "?source=active", "", 503)
	request("GET", "?source=bad", "", 400)
	original := "mode: rule\nlisteners: []\n"
	if err := os.WriteFile(cfg.Mihomo.Config, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	generated := request("GET", "", "", 200)
	if generated == "" || generated == original {
		t.Fatal("expected independent database preview")
	}
	manual := "# custom\nmode: direct\nlisteners: []\n"
	raw, _ := json.Marshal(gin.H{"config": manual})
	request("POST", "/apply", string(raw), 200)
	if got := request("GET", "?source=active", "", 200); got != manual {
		t.Fatalf("active after apply: %q", got)
	}
	request("POST", "/apply", "{", 400)
	request("POST", "/rollback", "", 200)
	if got := request("GET", "?source=active", "", 200); got != original {
		t.Fatalf("active after rollback: %q", got)
	}
	if got := request("POST", "/generate", "", 200); got != generated {
		t.Fatal("database preview changed")
	}
}

func TestExplicitRulesPersistSeparatelyFromServerDefaults(t *testing.T) {
	db, err := database.InitDB(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	r := gin.New()
	registerRoutingRoutes(r.Group("/api/v1"), db, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("PUT", "/api/v1/config/rules", bytes.NewBufferString(`["MATCH,DIRECT"]`)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	v, err := mihomoConfig.GetVisualConfig(db)
	if err != nil || v.DefaultClientRules || len(v.Rules) != 1 || v.Rules[0] != "MATCH,DIRECT" {
		t.Fatalf("stored visual rules: %+v %v", v, err)
	}
	sr := mihomoConfig.ServerRoutingConfig{Rules: []string{"MATCH,DIRECT", "DOMAIN-SUFFIX,example.org,REJECT", "MATCH,REJECT"}}
	if err := mihomoConfig.SaveServerRouting(db, sr); err != nil {
		t.Fatal(err)
	}
	raw, err := mihomoConfig.NewConfigEngine(db).GenerateFinalConfig()
	if err != nil || strings.Contains(raw, "default-client-rules") {
		t.Fatalf("generated config: %v %s", err, raw)
	}
	var doc struct{ Rules []string }
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Rules) != 2 || doc.Rules[0] != sr.Rules[1] || doc.Rules[1] != "MATCH,DIRECT" {
		t.Fatalf("generated rules: %v %v", doc.Rules, err)
	}
}
