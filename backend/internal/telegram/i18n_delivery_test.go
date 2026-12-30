package telegram

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTelegramTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.New(sqlite.Config{DriverName: database.SQLiteDriverName, DSN: ":memory:"}), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	pool.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&models.PanelSetting{}, &models.ProxyUser{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestTelegramI18nReportCounts(t *testing.T) {
	db := newTelegramTestDB(t)
	now := time.Now()
	users := []models.ProxyUser{
		{Username: "disabled", UUID: "1", SubToken: "a", Enabled: false},
		{Username: "expired", UUID: "2", SubToken: "b", Enabled: true, ExpireTime: now.Add(-time.Hour)},
		{Username: "at-limit", UUID: "3", SubToken: "c", Enabled: true, TrafficUsed: 10, TrafficLimit: 10},
		{Username: "expiring", UUID: "4", SubToken: "d", Enabled: true, ExpireTime: now.Add(time.Hour)},
		{Username: "unlimited", UUID: "5", SubToken: "e", Enabled: true, TrafficUsed: 50},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	report := NewScheduler(db, nil, nil, nil, "", "").buildReportMessage(Settings{Language: "en"})
	if !strings.Contains(report, Trf("en", "n_report_users", 5, 0, 3)) || !strings.Contains(report, Trf("en", "n_report_expiry", 1, 1)) {
		t.Fatalf("report should count three blocked accounts but only one at its traffic limit: %s", report)
	}
}

// Exercise the same persisted language and sendMessage path as an actual
// notification. The panel's "test message" uses a separate translation.
func TestTelegramI18nDelivery(t *testing.T) {
	db := newTelegramTestDB(t)
	u := models.ProxyUser{Username: "A<&>", Enabled: true, TrafficUsed: 9 << 30, TrafficLimit: 10 << 30, ExpireTime: time.Now().Add(36 * time.Hour)}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}

	inbox := make(chan sendMessageRequest, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/botfixture/sendMessage" {
			t.Errorf("unexpected Telegram request: %s %s", r.Method, r.URL.Path)
		}
		var msg sendMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Error(err)
			http.Error(w, "bad request", 400)
			return
		}
		select {
		case inbox <- msg:
		default:
			t.Error("too many notifications")
		}
		fmt.Fprint(w, `{"ok":true,"result":{}}`)
	}))
	defer server.Close()
	received := func(parts ...string) {
		t.Helper()
		// sendMessage is synchronous, so the handler has run when it returns.
		select {
		case msg := <-inbox:
			if msg.ChatID != "42" || msg.ParseMode != "HTML" || strings.Contains(msg.Text, "%!") || strings.Contains(msg.Text, "n_report_") {
				t.Errorf("bad notification: %+v", msg)
			}
			for _, part := range parts {
				if !strings.Contains(msg.Text, part) {
					t.Errorf("missing %q in %q", part, msg.Text)
				}
			}
		default:
			t.Fatalf("missing notification containing %q", parts)
		}
	}
	settings := DefaultSettings()
	settings.Enabled = true
	settings.BotToken = "fixture"
	settings.ChatIDs = []string{"42"}
	settings.APIServer = server.URL
	settings.NotifyOnLogin = true
	scheduler := NewScheduler(db, nil, nil, nil, "", "")
	const escaped = "A&lt;&amp;&gt;"
	const ip = "192.0.2.1"
	for _, lang := range SupportedBotLangs {
		settings.Language = lang
		if err := SaveSettings(db, settings); err != nil {
			t.Fatal(err)
		}
		NotifyLogin(db, u.Username, ip)
		catalog := botMessages[lang]
		received(fmt.Sprintf(catalog["n_login_ok"], escaped, ip, ""))
		scheduler.fireReport(settings)
		received(catalog["n_report_title"], fmt.Sprintf(catalog["n_report_users"], 1, 0, 0),
			fmt.Sprintf(catalog["n_report_traffic"], "9.00 GB"), fmt.Sprintf(catalog["n_report_expiry"], 1, 0))
	}

	// Original affected locale, including a regional code from bot settings.
	settings.Language = "ru-RU"
	settings.EnabledEvents = "login,crash,traffic,expiry"
	settings.TrafficWarnGB = 2
	settings.ExpiryWarnDays = 2
	settings.NotifyDailyDigest = true
	if err := SaveSettings(db, settings); err != nil {
		t.Fatal(err)
	}
	NotifyLogin(db, u.Username, ip)
	received("вход в панель", escaped, ip)
	NotifyLoginFailed(db, u.Username, ip)
	received("попытка входа", escaped, ip)
	NotifyCrash(db, nil)
	received("Сбой ядра", "Неизвестная ошибка")
	scheduler.fireReport(settings)
	received("Плановый отчёт", "Пользователей", "9.00 GB")
	notifier := NewNotifier(db)
	notifier.CheckAndNotify()
	received("трафика", escaped, "90%", "80%")
	received("трафика", escaped, "1.00 GB", "10.00 GB")
	received("Срок доступа", escaped)
	received("Осталось дней", escaped)
	received("Ежедневная сводка", "9.00 GB")

	bot := NewBot(db, nil, nil)
	bot.tgClient = NewClient(settings.BotToken, settings.ChatIDs, "", server.URL)
	bot.handleCommand(commandContext{ChatID: 42, IsBound: true, Text: "/start"})
	received("Добро пожаловать")
	if len(inbox) != 0 {
		t.Fatalf("unexpected additional notifications: %d", len(inbox))
	}
}
