package traffic

import (
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

// MaybeResetMonthlyTraffic resets all users' traffic counters once per calendar
// month, on the configured reset day (1-31) in PanelSetting key
// "traffic_reset_day".
//
// The check is "today >= the effective reset day", not "today == day":
//   - a panel that was down on the reset day (or a collector that failed that
//     tick) still resets on the next start instead of skipping a whole month;
//   - a configured day of 31 is clamped to the last day of shorter months
//     (Feb/Apr/Jun/Sep/Nov), which previously never matched.
//
// The claim marker and the counter reset share one transaction, so a failed
// reset no longer leaves "already reset today" behind and retries next tick.
func MaybeResetMonthlyTraffic(db *gorm.DB) {
	maybeResetMonthlyTrafficAt(db, time.Now())
}

// maybeResetMonthlyTrafficAt is the testable core: tests pin "now" to a short
// month instead of waiting for the calendar.
func maybeResetMonthlyTrafficAt(db *gorm.DB, now time.Time) {
	if db == nil {
		return
	}
	var daySetting models.PanelSetting
	// Find (not First) avoids GORM's "record not found" log on every collector
	// tick when the optional reset-day setting has never been configured.
	if err := db.Where("key = ?", "traffic_reset_day").Limit(1).Find(&daySetting).Error; err != nil {
		return
	}
	if daySetting.ID == 0 {
		return
	}
	day, err := strconv.Atoi(strings.TrimSpace(daySetting.Value))
	if err != nil || day < 1 || day > 31 {
		return
	}
	// time.Date(y, m+1, 0) is the last day of the current month.
	lastDayOfMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
	effectiveDay := day
	if effectiveDay > lastDayOfMonth {
		effectiveDay = lastDayOfMonth
	}
	if now.Day() < effectiveDay {
		return
	}

	// Month marker ("2026-12"). Month granularity makes the reset idempotent for
	// the rest of the month, including across restarts on later days.
	monthKey := now.Format("2006-01")

	var affected int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		var existing models.PanelSetting
		qerr := tx.Where("key = ?", "traffic_reset_last").First(&existing).Error
		switch {
		case qerr == nil:
			previous := strings.TrimSpace(existing.Value)
			// Accept the legacy "2006-01-02" values too: they share the month
			// prefix, so an upgrade cannot reset a month that already ran.
			if previous == monthKey || strings.HasPrefix(previous, monthKey) {
				return nil
			}
			existing.Value = monthKey
			if uerr := tx.Save(&existing).Error; uerr != nil {
				return uerr
			}
		case errors.Is(qerr, gorm.ErrRecordNotFound):
			if cerr := tx.Create(&models.PanelSetting{Key: "traffic_reset_last", Value: monthKey}).Error; cerr != nil {
				return cerr
			}
		default:
			return qerr
		}

		res := tx.Model(&models.ProxyUser{}).Where("1 = 1").Updates(map[string]interface{}{
			"traffic_used":   0,
			"upload_bytes":   0,
			"download_bytes": 0,
		})
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		return ClearAllNodeTraffic(tx)
	}); err != nil {
		log.Printf("traffic: monthly reset failed, will retry: %v", err)
		return
	}
	if affected == 0 {
		return
	}
	log.Printf("traffic: monthly reset applied for %s (day %d, %d users)", monthKey, effectiveDay, affected)
}
