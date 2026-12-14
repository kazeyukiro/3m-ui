package models

import "time"

type TrafficRecord struct {
	BaseModel

	ProxyUserID uint `gorm:"index:idx_traffic_records_user_created,priority:1;index;not null" json:"proxy_user_id"`
	// CreatedAt is redeclared (shadowing BaseModel.CreatedAt) so the table gets
	// a composite index for per-user time-range history queries and a plain
	// index for the retention/cleanup sweep. Both are additive and AutoMigrate
	// creates them on existing databases.
	CreatedAt     time.Time `gorm:"index:idx_traffic_records_user_created,priority:2;index:idx_traffic_records_created" json:"created_at"`
	UploadBytes   int64     `gorm:"not null;default:0" json:"upload_bytes"`
	DownloadBytes int64     `gorm:"not null;default:0" json:"download_bytes"`
	Online        bool      `gorm:"default:false" json:"online"`
}
