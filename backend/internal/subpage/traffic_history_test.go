package subpage

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRenderHTMLIncludesTrafficHistory(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:subpage-history?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.PanelSetting{}, &models.ProxyUser{}); err != nil {
		t.Fatal(err)
	}
	pu := models.ProxyUser{Username: "subhi", UUID: "subhi-uuid", SubToken: "tok123", Enabled: true}
	html, err := RenderHTML(db, pu, "https://sub.example/api/v1/client/sub/tok123", nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		`id="histCard"`,
		`data-url="https://sub.example/api/v1/client/sub/tok123/traffic/history"`,
		`id="histChartWrap"`,
		`histIntervals`,
		`histEmpty`,
		`traffic/history`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("rendered subscription HTML missing %q", want)
		}
	}
}
