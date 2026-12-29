package user

import (
	"fmt"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

// ResetTraffic clears upload/download/used counters for a proxy user and
// triggers a Mihomo credential reload so previously over-quota users can
// reconnect when still otherwise eligible.
func (s *Service) ResetTraffic(id uint) (*models.ProxyUser, error) {
	n, err := s.resetTraffic([]uint{id})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	u, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	if err := s.notifyCredentialsChanged(); err != nil {
		return u, fmt.Errorf("traffic reset, but Mihomo configuration could not be updated: %w", err)
	}
	return u, nil
}

// TrafficResetFields invalidates samples still in the collector as part of
// the same UPDATE that clears the persistent usage counters.
func TrafficResetFields() map[string]any {
	return map[string]any{
		"traffic_used":   0,
		"upload_bytes":   0,
		"download_bytes": 0,
		"traffic_epoch":  gorm.Expr("traffic_epoch + 1"),
	}
}

func (s *Service) resetTraffic(ids []uint) (int, error) {
	var n int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&models.ProxyUser{}).Where("id IN ?", ids).Updates(TrafficResetFields())
		if res.Error != nil {
			return fmt.Errorf("reset traffic: %w", res.Error)
		}
		n = res.RowsAffected
		if err := tx.Unscoped().Where("proxy_user_id IN ?", ids).Delete(&models.UserNodeTraffic{}).Error; err != nil {
			return fmt.Errorf("reset node traffic: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return int(n), nil
}
