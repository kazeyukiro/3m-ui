package traffic

import (
	"log"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

// MaybeApplyUserCycles applies per-user traffic reset and expire renewal.
// Safe to call frequently; each user is updated at most once per cycle window.
func MaybeApplyUserCycles(db *gorm.DB) {
	if db == nil {
		return
	}
	var users []models.ProxyUser
	if err := db.Where("traffic_reset_days > 0 OR expire_renew_days > 0").Find(&users).Error; err != nil {
		log.Printf("traffic: cycle query failed: %v", err)
		return
	}
	now := time.Now().UTC()
	for _, u := range users {
		updates := map[string]any{}
		reset := false
		if u.TrafficResetDays > 0 {
			if u.LastTrafficCycleReset == nil {
				// Enabling the cycle must not wipe current counters on the first tick.
				updates["last_traffic_cycle_reset"] = now
			} else {
				next := u.LastTrafficCycleReset.Add(time.Duration(u.TrafficResetDays) * 24 * time.Hour)
				if !now.Before(next) {
					reset = true
					updates = user.TrafficResetFields()
					updates["last_traffic_cycle_reset"] = now
				}
			}
		}
		if u.ExpireRenewDays > 0 && !u.ExpireTime.IsZero() && u.ExpireTime.Before(now) {
			// Only extend after the period has ended (avoids renewing every scheduler tick
			// while still inside a pre-expiry window).
			updates["expire_time"] = now.Add(time.Duration(u.ExpireRenewDays) * 24 * time.Hour)
		}
		if len(updates) == 0 {
			continue
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			// An intervening reset invalidates this snapshot; retry next tick.
			res := tx.Model(&models.ProxyUser{}).Where("id = ? AND traffic_epoch = ?", u.ID, u.TrafficEpoch).Updates(updates)
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			if reset {
				return tx.Unscoped().Where("proxy_user_id = ?", u.ID).Delete(&models.UserNodeTraffic{}).Error
			}
			return nil
		}); err != nil {
			log.Printf("traffic: cycle update user %d failed: %v", u.ID, err)
		}
	}
}
