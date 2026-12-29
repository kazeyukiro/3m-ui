package user_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/migration"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

func lifecycleDB(t *testing.T) *gorm.DB {
	t.Helper()
	security.InitCredentialKey("test-secret")
	db, err := database.InitDB(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return db
}

func TestDeleteDepletedRespectsFirstUse(t *testing.T) {
	db := lifecycleDB(t)
	svc := user.NewService(db)
	past := time.Now().UTC().Add(-time.Hour)
	for _, tc := range []struct {
		name  string
		first *time.Time
		used  int64
		keep  bool
	}{
		{"waiting", nil, 0, true}, {"started", &past, 0, false}, {"over", nil, 10, false},
	} {
		u := models.ProxyUser{Username: tc.name, UUID: tc.name, SubToken: tc.name, Enabled: true,
			StartOnFirstUse: true, ExpireDaysAfterFirst: 30, ExpireTime: past, FirstConnectedAt: tc.first,
			TrafficLimit: 10, TrafficUsed: tc.used}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if user.IsCredentialActive(u) != tc.keep {
			t.Fatalf("%s: unexpected active state", tc.name)
		}
		if err := db.Create(&models.ListenerUser{ListenerID: 1, ProxyUserID: u.ID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	n, err := svc.DeleteDepleted()
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, want 2: %v", n, err)
	}
	users, err := svc.GetAll()
	if err != nil || len(users) != 1 || users[0].Username != "waiting" {
		t.Fatalf("wrong users after cleanup: %v", err)
	}
	var binds []models.ListenerUser
	if err := db.Find(&binds).Error; err != nil || len(binds) != 1 || binds[0].ProxyUserID != users[0].ID {
		t.Fatalf("wrong remaining bindings: %v (%v)", binds, err)
	}
}

func TestExplicitEnabledSurvivesCreateAndImport(t *testing.T) {
	db := lifecycleDB(t)
	svc := user.NewService(db)
	yes, no := true, false
	for _, tc := range []struct {
		name    string
		enabled *bool
		want    bool
	}{
		{"default", nil, true}, {"active", &yes, true}, {"disabled", &no, false},
	} {
		u, err := svc.Create(user.CreateInput{Username: tc.name, Enabled: tc.enabled})
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.GetByID(u.ID)
		if err != nil || u.Enabled != tc.want || got.Enabled != tc.want {
			t.Errorf("%s: expected enabled=%v: %v", tc.name, tc.want, err)
		}
	}
	snap := &migration.Snapshot{Users: []migration.User{
		{Username: "import-disabled", Ref: "d", Enabled: false}, {Username: "import-enabled", Ref: "e", Enabled: true},
	}}
	if _, err := migration.Import(db, snap, migration.Options{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range snap.Users {
		var u models.ProxyUser
		if err := db.Where("username = ?", want.Username).First(&u).Error; err != nil || u.Enabled != want.Enabled {
			t.Errorf("%s: expected enabled=%v: %v", want.Username, want.Enabled, err)
		}
	}
}

func TestUserProfileEditPreservesConcurrentUsage(t *testing.T) {
	db := lifecycleDB(t)
	svc := user.NewService(db)
	u, err := svc.Create(user.CreateInput{Username: "editing"})
	if err != nil {
		t.Fatal(err)
	}
	// Complete a real sample after the profile SELECT, before writing the edit.
	sampled := false
	if err := db.Callback().Query().After("gorm:query").Register("test:sample", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.ProxyUser); !ok || sampled {
			return
		}
		sampled = true
		if err := traffic.NewUserService(db).AddSample(u.ID, 100, 200, true); err != nil {
			t.Fatal(err)
		}
		if err := user.TouchFirstUse(db, u.ID); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	remark := "updated"
	disabled := false
	got, err := svc.Update(u.ID, user.UpdateInput{Remark: &remark, Enabled: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	var r models.TrafficRecord
	if err := db.Where("proxy_user_id = ?", u.ID).First(&r).Error; err != nil {
		t.Fatal(err)
	}
	if got.Remark != remark || got.Enabled || got.FirstConnectedAt == nil || !got.Online || got.TrafficUsed != r.UploadBytes+r.DownloadBytes {
		t.Fatalf("profile lost simultaneous sample: used=%d, online=%v, first=%v", got.TrafficUsed, got.Online, got.FirstConnectedAt)
	}
	if err := svc.BindTelegram(u.ID, 42, "linked"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UnbindTelegram(u.ID); err != nil {
		t.Fatal(err)
	}
	after, err := svc.GetByID(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.TelegramID != 0 || after.TelegramName != "" || after.TrafficUsed != got.TrafficUsed || after.Enabled {
		t.Fatal("unbind left stale telegram data or modified other user fields")
	}
}
