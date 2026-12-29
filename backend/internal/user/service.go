package user

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

type Service struct {
	db        *gorm.DB
	syncState credentialSync
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type CreateInput struct {
	Username             string     `json:"username" binding:"required"`
	Password             string     `json:"password"`
	UUID                 string     `json:"uuid"`
	TrafficLimit         int64      `json:"traffic_limit"`
	IPLimit              int        `json:"ip_limit"`
	SubPullLimit         int        `json:"sub_pull_limit"`
	Remark               string     `json:"remark"`
	Group                string     `json:"group"`
	Tags                 string     `json:"tags"`
	TrafficResetDays     int        `json:"traffic_reset_days"`
	ExpireRenewDays      int        `json:"expire_renew_days"`
	StartOnFirstUse      bool       `json:"start_on_first_use"`
	ExpireDaysAfterFirst int        `json:"expire_days_after_first"`
	ExternalLinks        string     `json:"external_links"`
	ExpireTime           *time.Time `json:"expire_time"`
	Enabled              *bool      `json:"enabled"`
	TelegramID           int64      `json:"telegram_id"`
	TelegramName         string     `json:"telegram_name"`
}

type UpdateInput struct {
	Username             string     `json:"username"`
	Password             string     `json:"password"`
	UUID                 string     `json:"uuid"`
	TrafficLimit         *int64     `json:"traffic_limit"`
	IPLimit              *int       `json:"ip_limit"`
	SubPullLimit         *int       `json:"sub_pull_limit"`
	Remark               *string    `json:"remark"`
	Group                *string    `json:"group"`
	Tags                 *string    `json:"tags"`
	TrafficResetDays     *int       `json:"traffic_reset_days"`
	ExpireRenewDays      *int       `json:"expire_renew_days"`
	StartOnFirstUse      *bool      `json:"start_on_first_use"`
	ExpireDaysAfterFirst *int       `json:"expire_days_after_first"`
	ExternalLinks        *string    `json:"external_links"`
	ExpireTime           *time.Time `json:"expire_time"`
	Enabled              *bool      `json:"enabled"`
	TelegramID           *int64     `json:"telegram_id"`
	TelegramName         *string    `json:"telegram_name"`
}

type Credential struct{ Username, Password, UUID string }

func (s *Service) DB() *gorm.DB {
	if s == nil {
		return nil
	}
	return s.db
}

func (s *Service) GetAll() ([]models.ProxyUser, error) {
	var users []models.ProxyUser
	if err := s.db.Order("id desc").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (s *Service) GetByID(id uint) (*models.ProxyUser, error) {
	var u models.ProxyUser
	if err := s.db.First(&u, id).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) GetListeners(userID uint) ([]models.Listener, error) {
	var listeners []models.Listener
	err := s.db.Model(&models.Listener{}).Joins("JOIN listener_users ON listener_users.listener_id = listeners.id AND listener_users.deleted_at IS NULL").Where("listener_users.proxy_user_id = ?", userID).Order("listeners.id").Find(&listeners).Error
	return listeners, err
}

func IsCredentialActive(u models.ProxyUser) bool {
	return u.Enabled && !depleted(u, time.Now())
}

// A disabled account can still have time and traffic remaining. Cleanup
// ignores that administrative switch but shares the eligibility rules.
func depleted(u models.ProxyUser, now time.Time) bool {
	waiting := u.StartOnFirstUse && u.FirstConnectedAt == nil
	expired := !waiting && !u.ExpireTime.IsZero() && !u.ExpireTime.After(now)
	return expired || (u.TrafficLimit > 0 && u.TrafficUsed >= u.TrafficLimit)
}

// TouchFirstUse stamps FirstConnectedAt once and optionally starts the expiry clock.
func TouchFirstUse(db *gorm.DB, userID uint) error {
	if db == nil || userID == 0 {
		return nil
	}
	var u models.ProxyUser
	if err := db.Select("id", "start_on_first_use", "first_connected_at", "expire_days_after_first", "expire_time").First(&u, userID).Error; err != nil {
		return err
	}
	if u.FirstConnectedAt != nil {
		return nil
	}
	now := time.Now().UTC()
	updates := map[string]interface{}{"first_connected_at": now}
	if u.StartOnFirstUse && u.ExpireDaysAfterFirst > 0 {
		updates["expire_time"] = now.Add(time.Duration(u.ExpireDaysAfterFirst) * 24 * time.Hour)
	}
	return db.Model(&models.ProxyUser{}).Where("id = ? AND first_connected_at IS NULL", userID).Updates(updates).Error
}

// BindTelegram links a Telegram account (numeric chat/user ID + display name) to a proxy user.
func (s *Service) BindTelegram(userID uint, tgID int64, tgName string) error {
	if tgID == 0 {
		return errors.New("telegram id is required")
	}
	return s.updateFields(userID, map[string]any{
		"telegram_id":   tgID,
		"telegram_name": strings.TrimSpace(tgName),
	})
}

// UnbindTelegram removes the Telegram account link from a proxy user.
func (s *Service) UnbindTelegram(userID uint) error {
	return s.updateFields(userID, map[string]any{"telegram_id": 0, "telegram_name": ""})
}

// Only write fields owned by the caller. Metering, subscription pulls and
// first-use timestamps may have changed since the profile was fetched.
func (s *Service) updateFields(id uint, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	result := s.db.Model(&models.ProxyUser{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("update proxy user: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// GetByTelegramID looks up a proxy user by their linked Telegram chat/user ID.
func (s *Service) GetByTelegramID(tgID int64) (*models.ProxyUser, error) {
	if tgID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var u models.ProxyUser
	if err := s.db.Where("telegram_id = ?", tgID).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}
