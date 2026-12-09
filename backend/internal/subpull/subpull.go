package subpull

import (
	"errors"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

const window = 24 * time.Hour

var ErrLimitReached = errors.New("subscription pull limit reached")

// Enforce increments the user's successful subscription-pull counter when
// limit > 0. limit <= 0 means unlimited. Uses a rolling 24h window from the
// first pull in the window.
//
// The counter is advanced with a conditional UPDATE rather than a read, +1 in
// Go, write cycle: the "count < limit" test and the increment happen in a
// single statement, so two concurrent pulls can never both pass a stale count
// and silently exceed sub_pull_limit.
func Enforce(db *gorm.DB, userID uint, limit int) error {
	if db == nil || userID == 0 || limit <= 0 {
		return nil
	}
	now := time.Now().UTC()

	return db.Transaction(func(tx *gorm.DB) error {
		// Roll an expired window over first. Only the request that still sees
		// an expired (or missing) start updates it; the rest become no-ops.
		if err := tx.Model(&models.ProxyUser{}).
			Where("id = ? AND (sub_pull_window_start IS NULL OR sub_pull_window_start <= ?)",
				userID, now.Add(-window)).
			UpdateColumns(map[string]interface{}{
				"sub_pull_count":        0,
				"sub_pull_window_start": now,
			}).Error; err != nil {
			return err
		}

		// Prefer the DB value if the caller passed a stale limit.
		var u models.ProxyUser
		if err := tx.Select("id", "sub_pull_limit").First(&u, userID).Error; err != nil {
			return err
		}
		lim := u.SubPullLimit
		if lim <= 0 {
			lim = limit
		}
		if lim <= 0 {
			return nil
		}

		res := tx.Model(&models.ProxyUser{}).
			Where("id = ? AND sub_pull_count < ?", userID, lim).
			UpdateColumn("sub_pull_count", gorm.Expr("sub_pull_count + 1"))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrLimitReached
		}
		return nil
	})
}
