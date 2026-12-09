package converter

import (
	"path/filepath"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
)

// When a user's own credential cannot be materialised (password undecryptable
// after a credential_key rotation, etc.) the export used to fall back to the
// listener's entire credential slice — handing this subscriber the UUIDs and
// passwords of every other user bound to the same listener.
func TestUserBoundListenersDoesNotExportOtherUsersCredentials(t *testing.T) {
	security.InitCredentialKey("test-credential-key")

	db, err := database.InitDB(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	listener := models.Listener{
		Name:     "multi-user",
		Protocol: "shadowsocks",
		Port:     "18388",
		Enabled:  true,
		Config:   `{"cipher":"aes-128-gcm","password":"server-secret"}`,
	}
	if err := db.Create(&listener).Error; err != nil {
		t.Fatal(err)
	}

	encA, err := security.Encrypt("password-a")
	if err != nil {
		t.Fatal(err)
	}
	userA := models.ProxyUser{
		Username:          "user-a",
		UUID:              "uuid-user-a",
		PasswordEncrypted: encA,
		Enabled:           true,
		SubToken:          "sub-a",
	}
	// Not decryptable: simulates a rotated key.
	userB := models.ProxyUser{
		Username:          "user-b",
		UUID:              "uuid-user-b",
		PasswordEncrypted: "this-is-not-valid-ciphertext",
		Enabled:           true,
		SubToken:          "sub-b",
	}
	for _, u := range []*models.ProxyUser{&userA, &userB} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.ListenerUser{ListenerID: listener.ID, ProxyUserID: u.ID}).Error; err != nil {
			t.Fatal(err)
		}
	}

	_, filtered, err := userBoundListeners(db, userB)
	if err != nil {
		t.Fatalf("userBoundListeners: %v", err)
	}
	creds := filtered[listener.ID]
	if len(creds) == 0 {
		t.Fatal("no credentials produced for the bound user")
	}
	for _, c := range creds {
		if c.Username == "user-a" || c.UUID == "uuid-user-a" {
			t.Fatalf("subscription leaked another user's credential: %+v", c)
		}
	}
	if creds[0].UUID != "uuid-user-b" {
		t.Fatalf("expected the subscriber's own UUID, got %+v", creds[0])
	}
}
