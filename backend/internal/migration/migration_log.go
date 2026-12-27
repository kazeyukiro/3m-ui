package migration

import (
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

const migrationLogSettingKey = "migration_last_log"

// SaveMigrationLog stores the conversion log so the operator can download it
// after leaving the import page.
func SaveMigrationLog(db *gorm.DB, lines []string) error {
	if db == nil || !db.Migrator().HasTable(&models.PanelSetting{}) {
		return nil
	}
	raw := strings.Join(lines, "\n")
	var rows []models.PanelSetting
	if err := db.Unscoped().Where("key = ?", migrationLogSettingKey).Limit(1).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) > 0 {
		row := rows[0]
		row.Value = raw
		row.DeletedAt = gorm.DeletedAt{}
		return db.Unscoped().Save(&row).Error
	}
	return db.Create(&models.PanelSetting{Key: migrationLogSettingKey, Value: raw}).Error
}

// LoadMigrationLog returns the last stored conversion log.
func LoadMigrationLog(db *gorm.DB) (string, error) {
	if db == nil || !db.Migrator().HasTable(&models.PanelSetting{}) {
		return "", nil
	}
	var rows []models.PanelSetting
	if err := db.Where("key = ?", migrationLogSettingKey).Limit(1).Find(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0].Value, nil
}
