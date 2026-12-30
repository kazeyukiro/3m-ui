package models

import (
	"time"

	"gorm.io/gorm"
)

type TrafficRecord struct {
	BaseModel

	ProxyUserID uint `gorm:"index:idx_traffic_records_user_created,priority:1;index:idx_traffic_records_user_unix,priority:1;index;not null" json:"proxy_user_id"`
	// CreatedAt is redeclared (shadowing BaseModel.CreatedAt) so the table gets
	// a composite index for per-user time-range history queries and a plain
	// index for the retention/cleanup sweep. Both are additive and AutoMigrate
	// creates them on existing databases.
	CreatedAt time.Time `gorm:"index:idx_traffic_records_user_created,priority:2;index:idx_traffic_records_created" json:"created_at"`
	// CreatedAtUnix mirrors CreatedAt as an integer epoch so range filters and
	// bucketing can use an index instead of evaluating unixepoch(CASE ...) on
	// every row in the table.
	CreatedAtUnix int64 `gorm:"index:idx_traffic_records_user_unix,priority:2;index:idx_traffic_records_unix;not null;default:0" json:"-"`
	UploadBytes   int64 `gorm:"not null;default:0" json:"upload_bytes"`
	DownloadBytes int64 `gorm:"not null;default:0" json:"download_bytes"`
	Online        bool  `gorm:"default:false" json:"online"`
}

// BeforeCreate keeps CreatedAtUnix in sync for every insert path, including
// tests and migrations that set CreatedAt explicitly.
func (r *TrafficRecord) BeforeCreate(tx *gorm.DB) error {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	if r.CreatedAtUnix == 0 {
		r.CreatedAtUnix = r.CreatedAt.Unix()
	}
	return nil
}
