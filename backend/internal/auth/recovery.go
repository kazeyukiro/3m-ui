package auth

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

// RecoveryCodeCount is the number of single-use codes issued per generation.
const RecoveryCodeCount = 10

// recoveryAlphabet excludes visually ambiguous characters (0/O, 1/I/L).
const recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// normalizeRecoveryCode strips separators used for readability.
func normalizeRecoveryCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "-", "")
	code = strings.ReplaceAll(code, " ", "")
	return code
}

func validRecoveryCodeChars(code string) bool {
	if len(code) != 12 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(recoveryAlphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

func formatRecoveryCode(raw string) string {
	return raw[0:4] + "-" + raw[4:8] + "-" + raw[8:12]
}

func randomRecoveryCode() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	var raw strings.Builder
	for _, v := range b {
		raw.WriteByte(recoveryAlphabet[int(v)%len(recoveryAlphabet)])
	}
	return formatRecoveryCode(raw.String()), nil
}

func recoveryHashes(user *models.User) ([]string, error) {
	if user == nil || strings.TrimSpace(user.TOTPRecoveryHashes) == "" {
		return nil, nil
	}
	var hashes []string
	if err := json.Unmarshal([]byte(user.TOTPRecoveryHashes), &hashes); err != nil {
		return nil, fmt.Errorf("decode totp recovery hashes: %w", err)
	}
	return hashes, nil
}

func recoveryRemaining(user *models.User) int {
	hashes, err := recoveryHashes(user)
	if err != nil {
		return 0
	}
	return len(hashes)
}

// GenerateRecoveryCodes issues a fresh set of single-use recovery codes for
// the given user, replacing any previously issued codes. Only bcrypt hashes
// are stored in the database; the plaintext codes are returned once.
func GenerateRecoveryCodes(db *gorm.DB, userID uint) ([]string, error) {
	codes := make([]string, 0, RecoveryCodeCount)
	hashes := make([]string, 0, RecoveryCodeCount)
	for i := 0; i < RecoveryCodeCount; i++ {
		code, err := randomRecoveryCode()
		if err != nil {
			return nil, err
		}
		hash, err := HashPassword(normalizeRecoveryCode(code))
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
		hashes = append(hashes, hash)
	}
	encoded, err := json.Marshal(hashes)
	if err != nil {
		return nil, err
	}
	if err := db.Model(&models.User{}).Where("id = ?", userID).Update("totp_recovery_hashes", string(encoded)).Error; err != nil {
		return nil, err
	}
	return codes, nil
}

// ClearRecoveryCodes revokes all recovery codes for a user.
func ClearRecoveryCodes(db *gorm.DB, userID uint) error {
	return db.Model(&models.User{}).Where("id = ?", userID).Update("totp_recovery_hashes", "").Error
}

// VerifyAndConsumeRecoveryCode checks a plaintext recovery code against the
// stored bcrypt hashes and removes the matching hash on success. Each code can
// be used exactly once. The database update runs in a transaction to avoid
// double consumption from concurrent login attempts.
func VerifyAndConsumeRecoveryCode(db *gorm.DB, user *models.User, code string) (bool, error) {
	normalized := normalizeRecoveryCode(code)
	if !validRecoveryCodeChars(normalized) {
		return false, nil
	}
	if db == nil || user == nil || user.ID == 0 {
		return false, nil
	}
	matched := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var current models.User
		if err := tx.First(&current, user.ID).Error; err != nil {
			return err
		}
		hashes, err := recoveryHashes(&current)
		if err != nil || len(hashes) == 0 {
			return err
		}
		idx := -1
		for i, hash := range hashes {
			if CheckPasswordHash(normalized, hash) {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil
		}
		remaining := append(hashes[:idx:idx], hashes[idx+1:]...)
		encoded := ""
		if len(remaining) > 0 {
			raw, err := json.Marshal(remaining)
			if err != nil {
				return err
			}
			encoded = string(raw)
		}
		if err := tx.Model(&models.User{}).Where("id = ?", current.ID).Update("totp_recovery_hashes", encoded).Error; err != nil {
			return err
		}
		current.TOTPRecoveryHashes = encoded
		*user = current
		matched = true
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return matched, nil
}
