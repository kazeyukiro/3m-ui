package traffic

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

// RetentionSettingKey stores the traffic history retention policy (days) in
// PanelSetting. A missing or invalid value uses DefaultRetentionDays; an
// explicit 0 disables automatic cleanup.
const RetentionSettingKey = "traffic_retention_days"

// DefaultRetentionDays bounds traffic_records growth on fresh installs that
// have never configured a retention policy.
const DefaultRetentionDays = 30

// maxHistoryPoints bounds the number of returned buckets so a crafted
// interval/range pair cannot ask for an unbounded response.
const maxHistoryPoints = 1500

// HistoryPoint is one aggregated time bucket of a user's traffic history.
type HistoryPoint struct {
	Time          time.Time `json:"time"`
	UploadBytes   int64     `json:"upload_bytes"`
	DownloadBytes int64     `json:"download_bytes"`
}

// HistoryResponse is the payload of both the panel and the subscription-token
// traffic history APIs.
type HistoryResponse struct {
	UserID             uint           `json:"user_id"`
	Range              string         `json:"range"`
	From               time.Time      `json:"from"`
	To                 time.Time      `json:"to"`
	IntervalSeconds    int64          `json:"interval_seconds"`
	Points             []HistoryPoint `json:"points"`
	TotalUploadBytes   int64          `json:"total_upload_bytes"`
	TotalDownloadBytes int64          `json:"total_download_bytes"`
}

// HistoryParams are the user-supplied query options for history lookups.
type HistoryParams struct {
	Range    string // 1h, 6h, 24h, 7d, 30d, 90d (default 24h)
	Interval string // "auto" or <n>m / <n>h / <n>d
	Now      time.Time
}

// HistoryQueryError marks invalid request parameters (mapped to HTTP 400).
type HistoryQueryError struct{ Message string }

func (e *HistoryQueryError) Error() string { return e.Message }

var historyRanges = map[string]time.Duration{
	"1h":  time.Hour,
	"6h":  6 * time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
	"90d": 90 * 24 * time.Hour,
}

// autoIntervals keeps the auto chart around 60–120 points for every range.
var autoIntervals = map[string]time.Duration{
	"1h":  time.Minute,
	"6h":  5 * time.Minute,
	"24h": 15 * time.Minute,
	"7d":  2 * time.Hour,
	"30d": 6 * time.Hour,
	"90d": 24 * time.Hour,
}

func parseHistoryInterval(raw string) (time.Duration, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if len(raw) < 2 {
		return 0, &HistoryQueryError{Message: "interval must look like 5m, 1h or 1d"}
	}
	unit := raw[len(raw)-1]
	n, err := strconv.Atoi(raw[:len(raw)-1])
	if err != nil || n <= 0 {
		return 0, &HistoryQueryError{Message: "interval must look like 5m, 1h or 1d"}
	}
	var mult time.Duration
	switch unit {
	case 'm':
		mult = time.Minute
	case 'h':
		mult = time.Hour
	case 'd':
		mult = 24 * time.Hour
	default:
		return 0, &HistoryQueryError{Message: "interval unit must be m, h or d"}
	}
	return time.Duration(n) * mult, nil
}

// ParseHistoryParams validates range/interval and returns the resolved
// duration pair. Interval "auto" (or empty) picks a range-appropriate bucket.
func ParseHistoryParams(rangeRaw, intervalRaw string) (rangeDur, interval time.Duration, err error) {
	rng := strings.ToLower(strings.TrimSpace(rangeRaw))
	if rng == "" {
		rng = "24h"
	}
	rangeDur, ok := historyRanges[rng]
	if !ok {
		return 0, 0, &HistoryQueryError{Message: fmt.Sprintf("unsupported range %q (allowed: 1h, 6h, 24h, 7d, 30d, 90d)", rangeRaw)}
	}
	ivRaw := strings.ToLower(strings.TrimSpace(intervalRaw))
	if ivRaw == "" || ivRaw == "auto" {
		interval = autoIntervals[rng]
	} else {
		parsed, perr := parseHistoryInterval(ivRaw)
		if perr != nil {
			return 0, 0, perr
		}
		interval = parsed
	}
	if interval < time.Minute {
		return 0, 0, &HistoryQueryError{Message: "interval must be at least 1m"}
	}
	if int64(rangeDur/interval)+1 > maxHistoryPoints {
		return 0, 0, &HistoryQueryError{Message: fmt.Sprintf("interval %s is too small for range %s (max %d points)", interval, rng, maxHistoryPoints)}
	}
	return rangeDur, interval, nil
}

// normalizedCreatedAtSQL turns the stored created_at text into an
// ISO-8601 value SQLite's date functions can parse. The modernc SQLite
// driver writes time.Time using Go's time.String() layout
// ("2026-12-15 01:08:48.762360041 +0800 CST m=+..."), which SQLite cannot
// parse because of the numeric zone without colon and the trailing zone
// name/monotonic suffix. Other drivers (go-sqlite3) already store a
// parseable layout; those values pass through unchanged.
const normalizedCreatedAtSQL = `CASE
	WHEN instr(substr(created_at, 20), ' ') > 0 THEN
		substr(created_at, 1, 18 + instr(substr(created_at, 20), ' ')) ||
		substr(created_at, 20 + instr(substr(created_at, 20), ' '), 3) || ':' ||
		substr(created_at, 23 + instr(substr(created_at, 20), ' '), 2)
	ELSE created_at
END`

// QueryHistory aggregates traffic_records for one user into aligned time
// buckets. Aggregation happens in SQLite (unixepoch on the normalized
// created_at text); zero-filled buckets are emitted for the whole requested
// window so charts have a continuous timeline. Soft-deleted rows are excluded.
func QueryHistory(db *gorm.DB, userID uint, p HistoryParams) (HistoryResponse, error) {
	if db == nil {
		return HistoryResponse{}, errors.New("database is not configured")
	}
	if userID == 0 {
		return HistoryResponse{}, &HistoryQueryError{Message: "user_id is required"}
	}
	rng := strings.ToLower(strings.TrimSpace(p.Range))
	if rng == "" {
		rng = "24h"
	}
	rangeDur, interval, err := ParseHistoryParams(rng, p.Interval)
	if err != nil {
		return HistoryResponse{}, err
	}
	now := p.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC().Truncate(time.Second)
	from := now.Add(-rangeDur)
	intervalSec := int64(interval / time.Second)

	type bucketRow struct {
		Bucket int64
		Up     int64
		Down   int64
	}
	var rows []bucketRow
	// Rows written before the created_at_unix migration (or by legacy tools)
	// have unix=0; fall back to parsing created_at only for those rows so the
	// normal path stays index-friendly.
	err = db.Raw(historyQuerySQL(), historyQueryArgs(userID, from, now, intervalSec)...).Scan(&rows).Error
	if err != nil {
		return HistoryResponse{}, err
	}
	sums := make(map[int64]bucketRow, len(rows))
	for _, r := range rows {
		sums[r.Bucket] = r
	}
	startBucket := (from.Unix() / intervalSec) * intervalSec
	endBucket := (now.Unix() / intervalSec) * intervalSec
	points := make([]HistoryPoint, 0, (endBucket-startBucket)/intervalSec+1)
	var totalUp, totalDown int64
	for b := startBucket; b <= endBucket; b += intervalSec {
		r := sums[b]
		points = append(points, HistoryPoint{
			Time:          time.Unix(b, 0).UTC(),
			UploadBytes:   r.Up,
			DownloadBytes: r.Down,
		})
		totalUp += r.Up
		totalDown += r.Down
	}
	return HistoryResponse{
		UserID:             userID,
		Range:              rng,
		From:               from,
		To:                 now,
		IntervalSeconds:    intervalSec,
		Points:             points,
		TotalUploadBytes:   totalUp,
		TotalDownloadBytes: totalDown,
	}, nil
}

// historyQuerySQL splits backfilled rows from legacy unix=0 rows so SQLite can
// range-seek idx_traffic_records_user_unix even when the database has no
// ANALYZE statistics. The previous OR predicate scanned every row for the user.
func historyQuerySQL() string {
	return `SELECT bucket, COALESCE(SUM(up), 0) AS up, COALESCE(SUM(down), 0) AS down FROM (
		SELECT (created_at_unix / ?) * ? AS bucket, upload_bytes AS up, download_bytes AS down
		FROM traffic_records
		WHERE proxy_user_id = ? AND deleted_at IS NULL
			AND created_at_unix > 0 AND created_at_unix >= ? AND created_at_unix <= ?
		UNION ALL
		SELECT (CAST(unixepoch(` + normalizedCreatedAtSQL + `) AS INTEGER) / ?) * ? AS bucket, upload_bytes AS up, download_bytes AS down
		FROM traffic_records
		WHERE proxy_user_id = ? AND deleted_at IS NULL
			AND created_at_unix = 0
			AND unixepoch(` + normalizedCreatedAtSQL + `) >= ? AND unixepoch(` + normalizedCreatedAtSQL + `) <= ?
	) GROUP BY bucket ORDER BY bucket`
}

func historyQueryArgs(userID uint, from, now time.Time, intervalSec int64) []interface{} {
	return []interface{}{
		intervalSec, intervalSec, userID, from.Unix(), now.Unix(),
		intervalSec, intervalSec, userID, from.Unix(), now.Unix(),
	}
}

// CleanupFilter selects which traffic_records rows to purge. An empty filter
// (neither field set) purges every row. Rows are hard-deleted (including any
// soft-deleted rows) so the table actually shrinks; ProxyUser.TrafficUsed,
// UploadBytes and DownloadBytes are never touched.
type CleanupFilter struct {
	UserID *uint
	Before *time.Time
}

// CleanupHistory deletes matching traffic_records in batches of 1000 so a
// large purge does not hold a single long SQLite write lock.
func CleanupHistory(db *gorm.DB, f CleanupFilter) (int64, error) {
	if db == nil {
		return 0, errors.New("database is not configured")
	}
	const batch = 1000
	var total int64
	for {
		q := db.Unscoped().Model(&models.TrafficRecord{}).Select("id")
		if f.UserID != nil {
			q = q.Where("proxy_user_id = ?", *f.UserID)
		}
		if f.Before != nil {
			// created_at_unix = 0 means the row has not been backfilled yet.
			// 0 < cutoff is always true, so the indexed branch must require a
			// real timestamp and leave those rows to the created_at fallback.
			q = q.Where("(created_at_unix > 0 AND created_at_unix < ?) OR (created_at_unix = 0 AND unixepoch("+normalizedCreatedAtSQL+") < ?)", f.Before.Unix(), f.Before.Unix())
		}
		var ids []uint
		if err := q.Limit(batch).Find(&ids).Error; err != nil {
			return total, err
		}
		if len(ids) == 0 {
			break
		}
		res := db.Unscoped().Where("id IN ?", ids).Delete(&models.TrafficRecord{})
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if len(ids) < batch {
			break
		}
	}
	return total, nil
}

// RetentionDays returns the configured retention policy in days. A missing
// row or an invalid/negative value falls back to DefaultRetentionDays (30);
// an explicit "0" disables automatic cleanup. The cap is 3650 days.
func RetentionDays(db *gorm.DB) int {
	if db == nil {
		return DefaultRetentionDays
	}
	var row models.PanelSetting
	if err := db.Where("key = ?", RetentionSettingKey).First(&row).Error; err != nil {
		return DefaultRetentionDays
	}
	raw := strings.TrimSpace(row.Value)
	if raw == "" {
		return DefaultRetentionDays
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return DefaultRetentionDays
	}
	if n > 3650 {
		n = 3650
	}
	return n
}

// MaybeCleanupHistory applies the retention policy when one is configured.
func MaybeCleanupHistory(db *gorm.DB) (int64, error) {
	days := RetentionDays(db)
	if days <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	deleted, err := CleanupHistory(db, CleanupFilter{Before: &cutoff})
	if err != nil {
		log.Printf("traffic: retention cleanup failed: %v", err)
		return deleted, err
	}
	if deleted > 0 {
		log.Printf("traffic: retention policy (%d days) removed %d history rows", days, deleted)
	}
	return deleted, nil
}
