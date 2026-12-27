package auth

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/totp"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupRecoveryTest(t *testing.T) (*gorm.DB, *models.User) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	hash, err := HashPassword("correct-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatalf("totp secret: %v", err)
	}
	user := &models.User{
		Username:     "admin",
		PasswordHash: hash,
		Role:         "admin",
		TOTPSecret:   secret,
		TOTPEnabled:  true,
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return db, user
}

func TestRecoveryCodesAreHashedAndSingleUse(t *testing.T) {
	db, user := setupRecoveryTest(t)
	codes, err := GenerateRecoveryCodes(db, user.ID)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("got %d codes, want %d", len(codes), RecoveryCodeCount)
	}
	for _, code := range codes {
		if len(code) != 14 || !strings.Contains(code, "-") {
			t.Fatalf("unexpected code format %q", code)
		}
		if !validRecoveryCodeChars(normalizeRecoveryCode(code)) {
			t.Fatalf("invalid alphabet in %q", code)
		}
	}
	var stored models.User
	if err := db.First(&stored, user.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	for _, code := range codes {
		if strings.Contains(stored.TOTPRecoveryHashes, normalizeRecoveryCode(code)) {
			t.Fatalf("plaintext recovery code leaked into database")
		}
	}
	if got := recoveryRemaining(&stored); got != RecoveryCodeCount {
		t.Fatalf("remaining = %d, want %d", got, RecoveryCodeCount)
	}

	// Login with a recovery code in the TOTP field succeeds once.
	chosen := codes[3]
	res, err := Login(db, "test-jwt-secret", LoginInput{
		Username: "admin", Password: "correct-password", TOTPCode: chosen,
	})
	if err != nil || res == nil || res.Token == "" {
		t.Fatalf("login with recovery code failed: res=%+v err=%v", res, err)
	}
	if _, err := Login(db, "test-jwt-secret", LoginInput{
		Username: "admin", Password: "correct-password", RecoveryCode: strings.ToLower(chosen),
	}); err == nil || err.Error() != "invalid totp code" {
		t.Fatalf("reused recovery code should be rejected, err=%v", err)
	}

	// A real TOTP code still works after consuming a recovery code.
	code := currentTOTPCode(t, stored.TOTPSecret)
	if _, err := Login(db, "test-jwt-secret", LoginInput{
		Username: "admin", Password: "correct-password", TOTPCode: code,
	}); err != nil {
		t.Fatalf("login with totp code failed: %v", err)
	}
}

func TestRecoveryCodeRegenerationRevokesOldCodesAndRevokeClearsAll(t *testing.T) {
	db, user := setupRecoveryTest(t)
	oldCodes, err := GenerateRecoveryCodes(db, user.ID)
	if err != nil {
		t.Fatalf("generate old: %v", err)
	}
	newCodes, err := GenerateRecoveryCodes(db, user.ID)
	if err != nil {
		t.Fatalf("generate new: %v", err)
	}
	for _, code := range oldCodes {
		if ok, err := VerifyAndConsumeRecoveryCode(db, user, code); err != nil || ok {
			t.Fatalf("old code %q should be revoked: ok=%v err=%v", code, ok, err)
		}
	}
	ok, err := VerifyAndConsumeRecoveryCode(db, user, newCodes[0])
	if err != nil || !ok {
		t.Fatalf("new code should work: ok=%v err=%v", ok, err)
	}
	if err := ClearRecoveryCodes(db, user.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	var stored models.User
	if err := db.First(&stored, user.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := recoveryRemaining(&stored); got != 0 {
		t.Fatalf("remaining after revoke = %d, want 0", got)
	}
}
