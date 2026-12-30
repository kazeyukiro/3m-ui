package traffic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo/api"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newCollectorTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&models.ProxyUser{},
		&models.Listener{},
		&models.ListenerUser{},
		&models.TrafficRecord{},
		&models.UserNodeTraffic{},
		&models.PanelSetting{},
	); err != nil {
		t.Fatal(err)
	}
	return db
}

func seedCollectorFixture(t *testing.T, db *gorm.DB, multiplier float64) (models.ProxyUser, models.Listener) {
	t.Helper()
	u := models.ProxyUser{Username: "alice", UUID: "uuid-alice", SubToken: "token-alice", Enabled: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	l := models.Listener{Name: "node1", Protocol: "vless", Port: "443", Enabled: true, TrafficMultiplier: multiplier}
	if err := db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: l.ID, ProxyUserID: u.ID}).Error; err != nil {
		t.Fatal(err)
	}
	return u, l
}

type snapshotConn struct {
	ID       string
	Upload   int64
	Download int64
	User     string
}

func connectionsJSON(t *testing.T, uploadTotal, downloadTotal int64, conns ...snapshotConn) []byte {
	t.Helper()
	type metadata struct {
		Network     string `json:"network"`
		InboundName string `json:"inboundName"`
		InboundUser string `json:"inboundUser"`
	}
	type conn struct {
		ID       string    `json:"id"`
		Upload   int64     `json:"upload"`
		Download int64     `json:"download"`
		Metadata *metadata `json:"metadata,omitempty"`
	}
	out := struct {
		UploadTotal   int64  `json:"uploadTotal"`
		DownloadTotal int64  `json:"downloadTotal"`
		Connections   []conn `json:"connections"`
	}{UploadTotal: uploadTotal, DownloadTotal: downloadTotal}
	for _, c := range conns {
		out.Connections = append(out.Connections, conn{
			ID: c.ID, Upload: c.Upload, Download: c.Download,
			Metadata: &metadata{Network: "tcp", InboundName: "node1", InboundUser: c.User},
		})
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeMihomo serves the queued /connections payloads in order.
type fakeMihomo struct {
	mu       sync.Mutex
	payloads [][]byte
	statuses []int
	calls    int
}

func (f *fakeMihomo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/connections" {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := f.calls
	f.calls++
	if idx >= len(f.payloads) {
		idx = len(f.payloads) - 1
	}
	if f.statuses != nil && idx < len(f.statuses) && f.statuses[idx] != 0 {
		w.WriteHeader(f.statuses[idx])
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(f.payloads[idx])
}

func newTestCollector(t *testing.T, db *gorm.DB, f *fakeMihomo) *Collector {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &Collector{
		db:            db,
		client:        api.NewClient(srv.URL, ""),
		svc:           NewService(),
		userSvc:       NewUserService(db),
		prevConn:      make(map[string]connSample),
		pendingUser:   make(map[uint]userDelta),
		pendingNodes:  make(map[nodeKey]nodeDeltaAccum),
		pendingActive: make(map[uint]struct{}),
	}
}

func loadUser(t *testing.T, db *gorm.DB, id uint) models.ProxyUser {
	t.Helper()
	var u models.ProxyUser
	if err := db.First(&u, id).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// A connection present in the first snapshot after collector start may have
// been opened before the panel started; its lifetime counters must not be
// billed. Connections first seen later are new and their counters are credited
// on first sight, including connections that close before the next sample.
func TestCollectorCreditsNewConnectionsOnFirstSight(t *testing.T) {
	db := newCollectorTestDB(t)
	u, l := seedCollectorFixture(t, db, 1)
	f := &fakeMihomo{payloads: [][]byte{
		connectionsJSON(t, 1000, 5000, snapshotConn{ID: "adopted", Upload: 1000, Download: 5000, User: "alice"}),
		connectionsJSON(t, 1600, 11000,
			snapshotConn{ID: "adopted", Upload: 1500, Download: 7000, User: "alice"},
			snapshotConn{ID: "short", Upload: 100, Download: 4000, User: "alice"},
		),
		connectionsJSON(t, 1600, 11000),
	}}
	c := newTestCollector(t, db, f)

	if err := c.CollectOnce(); err != nil {
		t.Fatal(err)
	}
	if got := loadUser(t, db, u.ID); got.TrafficUsed != 0 || got.UploadBytes != 0 || got.DownloadBytes != 0 {
		t.Fatalf("adopted connection billed on first snapshot: %+v", got)
	}

	if err := c.CollectOnce(); err != nil {
		t.Fatal(err)
	}
	got := loadUser(t, db, u.ID)
	// adopted delta 500/2000 + short first-seen 100/4000.
	if got.UploadBytes != 600 || got.DownloadBytes != 6000 || got.TrafficUsed != 6600 {
		t.Fatalf("user totals = up %d down %d used %d, want 600/6000/6600", got.UploadBytes, got.DownloadBytes, got.TrafficUsed)
	}

	if err := c.CollectOnce(); err != nil {
		t.Fatal(err)
	}
	if after := loadUser(t, db, u.ID); after.TrafficUsed != 6600 {
		t.Fatalf("empty snapshot changed totals: %+v", after)
	}

	var node models.UserNodeTraffic
	if err := db.Where("proxy_user_id = ? AND listener_id = ?", u.ID, l.ID).First(&node).Error; err != nil {
		t.Fatal(err)
	}
	if node.UploadBytes != 600 || node.DownloadBytes != 6000 || node.TrafficUsed != 6600 {
		t.Fatalf("node totals = up %d down %d used %d, want 600/6000/6600", node.UploadBytes, node.DownloadBytes, node.TrafficUsed)
	}
}

// Sampling accumulates in memory; database rows only appear on FlushPending.
// A connection that is sampled once and gone before the next sample is still
// billed when the batch is flushed.
func TestCollectorSampleThenFlushBillsShortLivedConnection(t *testing.T) {
	db := newCollectorTestDB(t)
	u, _ := seedCollectorFixture(t, db, 1.5)
	f := &fakeMihomo{payloads: [][]byte{
		connectionsJSON(t, 0, 0),
		connectionsJSON(t, 100, 300, snapshotConn{ID: "short", Upload: 100, Download: 300, User: "alice"}),
		connectionsJSON(t, 100, 300),
	}}
	c := newTestCollector(t, db, f)

	if err := c.SampleOnce(); err != nil {
		t.Fatal(err)
	}
	if err := c.SampleOnce(); err != nil {
		t.Fatal(err)
	}
	if err := c.SampleOnce(); err != nil {
		t.Fatal(err)
	}
	if got := loadUser(t, db, u.ID); got.TrafficUsed != 0 {
		t.Fatalf("SampleOnce must not write user totals before flush: %+v", got)
	}
	if err := c.FlushPending(); err != nil {
		t.Fatal(err)
	}
	got := loadUser(t, db, u.ID)
	// 100/300 raw at multiplier 1.5 => 150/450 billable.
	if got.UploadBytes != 150 || got.DownloadBytes != 450 || got.TrafficUsed != 600 {
		t.Fatalf("billable totals = up %d down %d used %d, want 150/450/600", got.UploadBytes, got.DownloadBytes, got.TrafficUsed)
	}
	var node models.UserNodeTraffic
	if err := db.Where("proxy_user_id = ?", u.ID).First(&node).Error; err != nil {
		t.Fatal(err)
	}
	if node.UploadBytes != 100 || node.DownloadBytes != 300 || node.TrafficUsed != 400 {
		t.Fatalf("node raw totals = up %d down %d used %d, want 100/300/400", node.UploadBytes, node.DownloadBytes, node.TrafficUsed)
	}
}

// Sampling cadence backs off when idle and slows down for very large
// connection tables, while staying fast during active traffic.
func TestCollectorNextSampleInterval(t *testing.T) {
	c := &Collector{lastConnections: make([]ConnectionView, 10), lastTrafficAt: time.Now()}
	if got := c.NextSampleInterval(); got != activeSampleInterval {
		t.Fatalf("active small table interval = %v, want %v", got, activeSampleInterval)
	}
	c.lastTrafficAt = time.Now().Add(-3 * time.Second)
	if got := c.NextSampleInterval(); got != idleSampleInterval {
		t.Fatalf("idle interval = %v, want %v", got, idleSampleInterval)
	}
	c.lastTrafficAt = time.Now()
	c.lastConnections = make([]ConnectionView, 500)
	if got := c.NextSampleInterval(); got != mediumSampleInterval {
		t.Fatalf("500-connection interval = %v, want %v", got, mediumSampleInterval)
	}
	c.lastConnections = make([]ConnectionView, 2000)
	if got := c.NextSampleInterval(); got != idleSampleInterval {
		t.Fatalf("2000-connection interval = %v, want %v", got, idleSampleInterval)
	}
	if got := (*Collector)(nil).NextSampleInterval(); got != idleSampleInterval {
		t.Fatalf("nil collector interval = %v, want %v", got, idleSampleInterval)
	}
}

// After a failed fetch, connections that started during the outage are still
// credited in full on the next successful sample, while known connections are
// billed only for their growth.
func TestCollectorCreditsConnectionsStartedDuringOutage(t *testing.T) {
	db := newCollectorTestDB(t)
	u, _ := seedCollectorFixture(t, db, 1)
	f := &fakeMihomo{
		payloads: [][]byte{
			connectionsJSON(t, 100, 200, snapshotConn{ID: "a", Upload: 100, Download: 200, User: "alice"}),
			nil, // 500
			connectionsJSON(t, 160, 270,
				snapshotConn{ID: "a", Upload: 150, Download: 250, User: "alice"},
				snapshotConn{ID: "b", Upload: 10, Download: 20, User: "alice"},
			),
		},
		statuses: []int{0, http.StatusInternalServerError, 0},
	}
	c := newTestCollector(t, db, f)

	if err := c.CollectOnce(); err != nil {
		t.Fatal(err)
	}
	if err := c.CollectOnce(); err == nil {
		t.Fatal("expected error from failed mihomo fetch")
	}
	if err := c.CollectOnce(); err != nil {
		t.Fatal(err)
	}
	got := loadUser(t, db, u.ID)
	// a growth 50/50 + b first-seen 10/20.
	if got.UploadBytes != 60 || got.DownloadBytes != 70 || got.TrafficUsed != 130 {
		t.Fatalf("user totals = up %d down %d used %d, want 60/70/130", got.UploadBytes, got.DownloadBytes, got.TrafficUsed)
	}
}

func TestCollectorResolvesExactNamesBeforeAliases(t *testing.T) {
	for _, first := range []string{"alice", "Alice"} {
		t.Run(first, func(t *testing.T) {
			db := newResetTestDB(t)
			names := []string{"alice", "Alice"}
			if first == "Alice" {
				names[0], names[1] = names[1], names[0]
			}
			ids := map[string]uint{}
			for i, name := range names {
				u := models.ProxyUser{Username: name, UUID: []string{"a1-11", "b2-22"}[i], SubToken: name, Enabled: true}
				if err := db.Create(&u).Error; err != nil {
					t.Fatal(err)
				}
				ids[name] = u.ID
			}
			_, index, err := (&Collector{db: db}).loadUserIdentities()
			if err != nil {
				t.Fatal(err)
			}
			for name, want := range ids {
				if got, ok := resolveProxyUser(index, name); !ok || got != want {
					t.Errorf("name %s resolved to %d, expected %d", name, got, want)
				}
			}
			if _, ok := resolveProxyUser(index, "ALICE"); ok {
				t.Fatal("ambiguous folded name should remain unattributed")
			}
		})
	}
}

func TestCollectorChecksListenerBinding(t *testing.T) {
	db := newResetTestDB(t)
	u, _ := seedCollectorFixture(t, db, 1)
	other := models.ProxyUser{Username: "other", UUID: "0a-12-34", SubToken: "other", Enabled: true}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	f := &fakeMihomo{payloads: [][]byte{
		connectionsJSON(t, 0, 0),
		connectionsJSON(t, 123, 0, snapshotConn{ID: "a", Upload: 123, User: "0A1234"}),
	}}
	c := newTestCollector(t, db, f)
	for i := 0; i < 2; i++ {
		if err := c.CollectOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if c.CurrentConnections()[0].ProxyUserID != nil || loadUser(t, db, u.ID).TrafficUsed != 0 || loadUser(t, db, other.ID).TrafficUsed != 0 {
		t.Fatal("inbound UUID not bound to this listener was charged")
	}
}
