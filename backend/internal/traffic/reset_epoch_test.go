package traffic

import (
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func TestResetDropsOnlyPreResetDeltas(t *testing.T) {
	for _, reset := range []string{"manual", "batch", "monthly", "cycle"} {
		t.Run(reset, func(t *testing.T) {
			db := newResetTestDB(t)
			u, _ := seedCollectorFixture(t, db, 2)
			svc := user.NewService(db)
			f := &fakeMihomo{payloads: [][]byte{
				connectionsJSON(t, 0, 0),
				connectionsJSON(t, 100, 0, snapshotConn{ID: "a", Upload: 100, User: "alice"}),
				connectionsJSON(t, 110, 20, snapshotConn{ID: "a", Upload: 110, Download: 20, User: "alice"}),
			}}
			c := newTestCollector(t, db, f)
			if err := c.SampleOnce(); err != nil {
				t.Fatal(err)
			}
			if err := c.SampleOnce(); err != nil {
				t.Fatal(err)
			}
			switch reset {
			case "manual":
				if _, err := svc.ResetTraffic(u.ID); err != nil {
					t.Fatal(err)
				}
				// No new sample yet. Flushing the old batch cannot restore usage.
				if err := c.FlushPending(); err != nil {
					t.Fatal(err)
				}
				if got := loadUser(t, db, u.ID); got.TrafficUsed != 0 {
					t.Fatalf("reset restored %d bytes", got.TrafficUsed)
				}
			case "batch":
				if _, err := svc.Batch(user.BatchResetTraffic, []uint{u.ID}, user.BatchOpts{}); err != nil {
					t.Fatal(err)
				}
			case "monthly":
				setResetDay(t, db, "1")
				MaybeResetMonthlyTraffic(db)
			case "cycle":
				if err := db.Model(&u).Updates(map[string]any{"traffic_reset_days": 1, "last_traffic_cycle_reset": time.Now().Add(-48 * time.Hour)}).Error; err != nil {
					t.Fatal(err)
				}
				MaybeApplyUserCycles(db)
			}
			if err := c.CollectOnce(); err != nil {
				t.Fatal(err)
			}
			got := loadUser(t, db, u.ID)
			if got.TrafficUsed != 60 || got.UploadBytes != 20 || got.DownloadBytes != 40 {
				t.Fatalf("post-reset total %d want 60", got.TrafficUsed)
			}
			checkBilled(t, db, u.ID, 20, 40, false)
		})
	}
}

func TestResetRollsBackNodeDeleteFailure(t *testing.T) {
	for _, reset := range []string{"manual", "batch", "cycle"} {
		t.Run(reset, func(t *testing.T) {
			db := newResetTestDB(t)
			u, l := seedCollectorFixture(t, db, 1)
			if err := NewUserService(db).AddSampleDetailed(u.ID, 5, 6, []NodeDelta{{ListenerID: l.ID, Up: 5, Down: 6}}, true); err != nil {
				t.Fatal(err)
			}
			if err := db.Exec("CREATE TRIGGER fail_delete BEFORE DELETE ON user_node_traffics BEGIN SELECT RAISE(ABORT, 'blocked'); END").Error; err != nil {
				t.Fatal(err)
			}
			svc := user.NewService(db)
			switch reset {
			case "manual":
				if _, err := svc.ResetTraffic(u.ID); err == nil {
					t.Fatal("expected reset failure")
				}
			case "batch":
				if n, err := svc.Batch(user.BatchResetTraffic, []uint{u.ID}, user.BatchOpts{}); err == nil || n != 0 {
					t.Fatal("expected batch failure")
				}
			case "cycle":
				if err := db.Model(&u).Updates(map[string]any{"traffic_reset_days": 1, "last_traffic_cycle_reset": time.Now().Add(-48 * time.Hour)}).Error; err != nil {
					t.Fatal(err)
				}
				MaybeApplyUserCycles(db)
			}
			got := loadUser(t, db, u.ID)
			if got.TrafficUsed != 11 || got.UploadBytes != 5 || got.DownloadBytes != 6 {
				t.Fatalf("counters changed on rollback: %d", got.TrafficUsed)
			}
			checkBilled(t, db, u.ID, 5, 6, false)
		})
	}
}

func TestFlushRetryPreservesChargesAcrossReset(t *testing.T) {
	for _, mode := range []string{"retry", "reset"} {
		t.Run(mode, func(t *testing.T) {
			db := newResetTestDB(t)
			u, l := seedCollectorFixture(t, db, 1)
			f := &fakeMihomo{payloads: [][]byte{
				connectionsJSON(t, 0, 0),
				connectionsJSON(t, 50, 0, snapshotConn{ID: "a", Upload: 50, User: "alice"}),
				connectionsJSON(t, 65, 0, snapshotConn{ID: "a", Upload: 65, User: "alice"}),
			}}
			c := newTestCollector(t, db, f)
			if err := c.SampleOnce(); err != nil {
				t.Fatal(err)
			}
			if err := db.Exec("CREATE TRIGGER fail_insert BEFORE INSERT ON user_node_traffics BEGIN SELECT RAISE(ABORT, 'blocked'); END").Error; err != nil {
				t.Fatal(err)
			}
			if err := c.CollectOnce(); err != nil {
				t.Fatal(err)
			}
			if got := loadUser(t, db, u.ID); got.TrafficUsed != 0 {
				t.Fatal("partial sample survived failed transaction")
			}
			if err := db.Exec("DROP TRIGGER fail_insert").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&l).Update("traffic_multiplier", 2).Error; err != nil {
				t.Fatal(err)
			}
			want := int64(80)
			if mode == "reset" {
				if _, err := user.NewService(db).ResetTraffic(u.ID); err != nil {
					t.Fatal(err)
				}
				want = 30
			}
			if err := c.CollectOnce(); err != nil {
				t.Fatal(err)
			}
			if err := c.FlushPending(); err != nil {
				t.Fatal(err)
			}
			checkBilled(t, db, u.ID, want, 0, false)
			var records []models.TrafficRecord
			if err := db.Where("proxy_user_id = ?", u.ID).Find(&records).Error; err != nil || len(records) != 1 || records[0].UploadBytes != want {
				t.Fatalf("wrong records %+v %v", records, err)
			}
		})
	}
}
