package migraterouting_test

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/migraterouting"
	"github.com/kazeyukiro/3m-ui/backend/internal/migration"
	mihomoConfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestApplyMigrationRoutingWithRenameAndLog(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&models.PanelSetting{}, &models.Listener{}, &models.ProxyUser{}, &models.ListenerUser{}); err != nil {
		t.Fatal(err)
	}
	// Pre-existing conflicting outbound and trailing MATCH.
	if err := mihomoConfig.SaveServerRouting(db, mihomoConfig.ServerRoutingConfig{
		Proxies: []mihomoConfig.ProxyEntry{{Name: "proxy-us", Type: "socks5", Server: "127.0.0.1", Port: 1080}},
		Rules:   []string{"MATCH,DIRECT"},
	}); err != nil {
		t.Fatal(err)
	}
	snap := &migration.Snapshot{
		Source: migration.SourceXray,
		Outbounds: []migration.ParsedOutbound{
			{Name: "proxy-us", Kind: "proxy", Type: "socks5", Config: `{"name":"proxy-us","type":"socks5","server":"10.0.0.2","port":1080}`},
			{Name: "grp", Kind: "group", Type: "select", Proxies: []string{"proxy-us", "missing-one"}},
		},
		Routing: []string{"DOMAIN-SUFFIX,example.com,proxy-us"},
	}
	res, err := migration.Import(db, snap, migration.Options{ApplyRouting: migraterouting.ApplyMigrationRouting})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.OutboundsCreated != 2 || res.RulesCreated != 1 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	sr, err := mihomoConfig.GetServerRouting(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(sr.Proxies) != 2 || sr.Proxies[1].Name != "proxy-us_imported" {
		t.Fatalf("rename not applied: %+v", sr.Proxies)
	}
	if len(sr.Groups) != 1 || len(sr.Groups[0].Proxies) != 1 || sr.Groups[0].Proxies[0] != "proxy-us_imported" {
		t.Fatalf("group members not rewritten/filtered: %+v", sr.Groups)
	}
	last := sr.Rules[len(sr.Rules)-1]
	if last != "MATCH,DIRECT" {
		t.Fatalf("MATCH must stay last, got %v", sr.Rules)
	}
	foundRule := false
	for _, r := range sr.Rules {
		if r == "DOMAIN-SUFFIX,example.com,proxy-us_imported" {
			foundRule = true
		}
	}
	if !foundRule {
		t.Fatalf("rule target not renamed: %v", sr.Rules)
	}
	logText, err := migration.LoadMigrationLog(db)
	if err != nil || !strings.Contains(logText, `IMPORT proxy "proxy-us"`) {
		t.Fatalf("migration log missing import lines: %q err=%v", logText, err)
	}
}
