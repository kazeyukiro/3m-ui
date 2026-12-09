package listener

import (
	"path/filepath"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

type noopApplier struct{}

func (noopApplier) ApplyConfig(string) error { return nil }

// A panel save only submits the fields the form renders. Update must not wipe
// the columns owned by templates / API clients / the runtime (proxy, rule,
// routing_mark, status, type, listen, tls) or the row's CreatedAt.
func TestUpdateKeepsServerOwnedColumns(t *testing.T) {
	dir := t.TempDir()
	db, err := database.InitDB(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	svc := NewService(db, filepath.Join(dir, "config.yaml"), noopApplier{})

	original := models.Listener{
		Name:        "keep-fields",
		Protocol:    "shadowsocks",
		Type:        "shadowsocks",
		Port:        "18388",
		BindAddress: "0.0.0.0",
		Listen:      "127.0.0.1",
		TLS:         true,
		Enabled:     true,
		Config:      `{"cipher":"aes-128-gcm","password":"secret"}`,
		Proxy:       "direct",
		Rule:        "MATCH,DIRECT",
		Status:      "active",
		RoutingMark: 233,

		TrafficMultiplier: 1.5,
	}
	if err := db.Create(&original).Error; err != nil {
		t.Fatalf("create listener: %v", err)
	}

	// Exactly what the UI posts on edit: no type/listen/tls/proxy/rule/status.
	update := models.Listener{
		Name:        "keep-fields",
		Protocol:    "shadowsocks",
		Port:        "18389",
		BindAddress: "0.0.0.0",
		UDP:         false,
		Enabled:     false,
		Config:      `{"cipher":"aes-128-gcm","password":"secret"}`,
	}
	update.ID = original.ID
	if err := svc.Update(&update); err != nil {
		t.Fatalf("update listener: %v", err)
	}

	var got models.Listener
	if err := db.First(&got, original.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Type != "shadowsocks" || got.Listen != "127.0.0.1" || !got.TLS {
		t.Fatalf("transport columns were reset: %+v", got)
	}
	if got.Proxy != "direct" || got.Rule != "MATCH,DIRECT" || got.Status != "active" || got.RoutingMark != 233 {
		t.Fatalf("server-owned columns were reset: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatalf("created_at was reset to zero: %+v", got)
	}
	if got.TrafficMultiplier != 1.5 {
		t.Fatalf("traffic_multiplier omitted by the request must be preserved, got %v", got.TrafficMultiplier)
	}
	// Editable columns must still be written, including intentional false.
	if got.Port != "18389" || got.Enabled {
		t.Fatalf("editable columns were not applied: %+v", got)
	}
	// The returned struct must also reflect the persisted row.
	if update.Proxy != "direct" || update.Status != "active" {
		t.Fatalf("Update returned a struct with cleared columns: %+v", update)
	}
}
