package user

import (
	"fmt"
	"log"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

func (s *Service) Delete(id uint) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		// Hard-delete bindings + user so the unique username/uuid indexes can be
		// reused (soft-delete would block recreate-after-delete).
		if err := tx.Unscoped().Where("proxy_user_id = ?", id).Delete(&models.ListenerUser{}).Error; err != nil {
			return err
		}
		return tx.Unscoped().Delete(&models.ProxyUser{}, id).Error
	}); err != nil {
		return err
	}
	if err := s.notifyCredentialsChanged(); err != nil {
		return fmt.Errorf("proxy user deleted, but Mihomo configuration could not be updated: %w", err)
	}
	return nil
}

// DeleteDepleted removes proxy users that are expired or over traffic quota
// (remove expired or over-quota users). Merely disabled users are kept so admins
// can re-enable them. Returns the number of deleted rows.
func (s *Service) DeleteDepleted() (int, error) {
	var deleted int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Select candidates inside the same SQLite transaction as the deletes.
		// A renewal or reset committed before this transaction must be honored.
		var users []models.ProxyUser
		if err := tx.Select("id", "start_on_first_use", "first_connected_at", "expire_time", "traffic_used", "traffic_limit").Find(&users).Error; err != nil {
			return err
		}
		now := time.Now()
		var ids []uint
		for _, u := range users {
			if depleted(u, now) {
				ids = append(ids, u.ID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Unscoped().Where("proxy_user_id IN ?", ids).Delete(&models.ListenerUser{}).Error; err != nil {
			return err
		}
		res := tx.Unscoped().Where("id IN ?", ids).Delete(&models.ProxyUser{})
		deleted = res.RowsAffected
		return res.Error
	})
	if err != nil || deleted == 0 {
		return 0, err
	}
	if err := s.notifyCredentialsChanged(); err != nil {
		log.Printf("warning: credentials changed notification failed: %v", err)
	}
	return int(deleted), nil
}
