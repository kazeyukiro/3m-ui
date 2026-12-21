package config_test

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/migration"
	mihomoConfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
)

// buildSUIDB builds a minimal but real s-ui SQLite backup containing one naive
// inbound bound to one client, mirroring alireza0/s-ui's on-disk table shapes.
func buildSUIDB(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sui.db")
	db, err := sql.Open(database.SQLiteDriverName, path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE inbounds (id INTEGER PRIMARY KEY AUTOINCREMENT, type TEXT, tag TEXT,
			enable INTEGER, tls_id INTEGER, addrs TEXT, out_json TEXT, options TEXT)`,
		`INSERT INTO inbounds (id,type,tag,enable,tls_id,options)
			VALUES (1,'naive','naive-in',1,0,'{"listen":"0.0.0.0","listen_port":9443,"network":"udp","quic_congestion_control":"bbr"}')`,
		`CREATE TABLE tls (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, server TEXT, client TEXT)`,
		`CREATE TABLE clients (id INTEGER PRIMARY KEY AUTOINCREMENT, enable INTEGER,
			name TEXT, config TEXT, inbounds TEXT, links TEXT, volume INTEGER, expiry INTEGER,
			down INTEGER, up INTEGER, desc TEXT, "group" TEXT, remark TEXT,
			created_at INTEGER, online_at INTEGER, delay_start INTEGER, auto_reset INTEGER,
			reset_days INTEGER, next_reset INTEGER, total_up INTEGER, total_down INTEGER)`,
		`INSERT INTO clients (id,enable,name,config,inbounds,volume,expiry,up,down)
			VALUES (1,1,'alice','{"naive":{"username":"alice","password":"naive-secret"}}','[1]',0,0,0,0)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			t.Fatalf("exec %q: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("db/sui.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestNaiveMigrationEndToEnd is the full real-machine path: parse a real s-ui
// backup, import it into a fresh panel DB, enable the imported listener, wire
// the credential provider, and generate the final Mihomo config. A naive
// inbound must survive as a naive listener (not be skipped or downgraded).
func TestNaiveMigrationEndToEnd(t *testing.T) {
	// The app initializes this key at startup; Import encrypts migrated
	// credentials with it, and generation later decrypts them.
	security.InitCredentialKey("test-secret")
	snap, err := migration.Parse(bytes.NewReader(buildSUIDB(t)))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Nodes) != 1 || snap.Nodes[0].Protocol != "naive" {
		t.Fatalf("expected one naive node, got %+v", snap.Nodes)
	}

	dbPath := filepath.Join(t.TempDir(), "panel.db")
	db, err := database.InitDB(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migration.Import(db, snap, migration.Options{ConflictSuffix: "_t"}); err != nil {
		t.Fatalf("import: %v", err)
	}
	var listeners []models.Listener
	if err := db.Find(&listeners).Error; err != nil {
		t.Fatal(err)
	}
	if len(listeners) != 1 || listeners[0].Protocol != "naive" {
		t.Fatalf("imported listeners = %+v", listeners)
	}
	// Enable the imported listener and bind the migrated user to it.
	if err := db.Model(&listeners[0]).Update("enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	var users []models.ProxyUser
	if err := db.Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 {
		t.Fatalf("imported users = %d", len(users))
	}
	// Import already created the binding between the migrated listener and
	// its user; verify it is there rather than inserting a duplicate.
	var bindings []models.ListenerUser
	if err := db.Find(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 || bindings[0].ListenerID != listeners[0].ID || bindings[0].ProxyUserID != users[0].ID {
		t.Fatalf("imported bindings = %+v", bindings)
	}
	// Wire credentials exactly as the app does: from active bindings.
	prev := mihomoConfig.CredentialProvider
	mihomoConfig.CredentialProvider = func() (map[uint][]mihomoConfig.Credential, error) {
		return map[uint][]mihomoConfig.Credential{
			listeners[0].ID: {{Username: users[0].Username, Password: "naive-secret"}},
		}, nil
	}
	defer func() { mihomoConfig.CredentialProvider = prev }()

	finalYAML, err := mihomoConfig.NewConfigEngine(db).GenerateFinalConfig()
	if err != nil {
		t.Fatalf("GenerateFinalConfig: %v", err)
	}

	// Parse the real generated YAML and assert the naive listener survived
	// migration with its documented fields intact.
	type naiveUser struct {
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	}
	type naiveListener struct {
		Type                 string      `yaml:"type"`
		Name                 string      `yaml:"name"`
		Port                 int         `yaml:"port"`
		CongestionController string      `yaml:"congestion-controller"`
		Network              []string    `yaml:"network"`
		Users                []naiveUser `yaml:"users"`
	}
	var decoded struct {
		Listeners []naiveListener `yaml:"listeners"`
	}
	if err := yaml.Unmarshal([]byte(finalYAML), &decoded); err != nil {
		t.Fatalf("decode final config: %v\n%s", err, finalYAML)
	}
	var naive *naiveListener
	for i := range decoded.Listeners {
		if decoded.Listeners[i].Type == "naive" {
			naive = &decoded.Listeners[i]
			break
		}
	}
	if naive == nil {
		t.Fatalf("final config has no naive listener:\n%s", finalYAML)
	}
	if naive.Name != "naive-in" || naive.Port != 9443 {
		t.Fatalf("naive listener identity = %q:%d, want naive-in:9443", naive.Name, naive.Port)
	}
	if naive.CongestionController != "bbr" {
		t.Fatalf("naive congestion-controller = %q, want bbr", naive.CongestionController)
	}
	// Source network was "udp", so the mapping must produce exactly [udp].
	if len(naive.Network) != 1 || naive.Network[0] != "udp" {
		t.Fatalf("naive network = %v, want [udp]", naive.Network)
	}
	if len(naive.Users) != 1 || naive.Users[0].Username != "alice" || naive.Users[0].Password != "naive-secret" {
		t.Fatalf("naive users = %+v, want [{alice naive-secret}]", naive.Users)
	}
}

// Guard the snapshot-shape assertion without importing config into migration.
func TestMigratedNaiveSnapshotShape(t *testing.T) {
	snap, err := migration.Parse(bytes.NewReader(buildSUIDB(t)))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(snap.Nodes[0].Config), &cfg); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["users"]; !ok {
		t.Fatalf("migrated naive config must keep a users array: %s", snap.Nodes[0].Config)
	}
}
