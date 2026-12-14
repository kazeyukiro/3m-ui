package traffic

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

type Handler struct {
	service   *Service
	collector *Collector
	db        *gorm.DB
}

func NewHandler(service *Service, collector *Collector, db *gorm.DB) *Handler {
	return &Handler{service: service, collector: collector, db: db}
}

// RegisterRoutes mounts the traffic endpoints under the given group,
// following the same RegisterRoutes(rg) convention used by the
// user/node/subscription packages.
func RegisterRoutes(rg *gin.RouterGroup, h *Handler) {
	rg.GET("/status", h.Status)
	rg.GET("/users", h.Users)
	rg.GET("/connections", h.Connections)
	rg.GET("/history", h.History)
	rg.DELETE("/history", h.DeleteHistory)
}

// Status returns the current global traffic snapshot (rate + cumulative
// totals + active connection count), as last collected by the scheduler.
func (h *Handler) Status(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusOK, Snapshot{})
		return
	}
	c.JSON(http.StatusOK, h.service.Current())
}

// Users returns per-proxy-user traffic data.
func (h *Handler) Users(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusOK, []UserTraffic{})
		return
	}
	var users []models.ProxyUser
	if err := h.db.Order("id desc").Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	rates := map[uint]UserRate{}
	if h.collector != nil {
		rates = h.collector.UserRates()
	}
	out := make([]UserTraffic, 0, len(users))
	for _, u := range users {
		rate := rates[u.ID]
		out = append(out, UserTraffic{
			UserID: u.ID, Username: u.Username,
			UploadBytes: u.UploadBytes, DownloadBytes: u.DownloadBytes,
			Online: u.Online, TrafficUsed: u.TrafficUsed, TrafficLimit: u.TrafficLimit,
			ExpireTime: u.ExpireTime, LastSeen: u.LastSeen,
			Blocked:      !user.IsCredentialActive(u),
			UploadRate:   rate.UploadRate,
			DownloadRate: rate.DownloadRate,
		})
	}
	c.JSON(http.StatusOK, out)
}

// History returns aggregated traffic history for one proxy user.
// GET /api/v1/traffic/history?user_id=1&range=24h&interval=auto
func (h *Handler) History(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database is not configured"})
		return
	}
	rawID := strings.TrimSpace(c.Query("user_id"))
	uid, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil || uid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id is required"})
		return
	}
	var count int64
	if err := h.db.Model(&models.ProxyUser{}).Where("id = ?", uid).Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if count == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	resp, err := QueryHistory(h.db, uint(uid), HistoryParams{
		Range:    c.Query("range"),
		Interval: c.Query("interval"),
	})
	if err != nil {
		var qerr *HistoryQueryError
		if errors.As(err, &qerr) {
			c.JSON(http.StatusBadRequest, gin.H{"error": qerr.Message})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// DeleteHistory purges stored traffic history globally (no user_id) or for a
// single user (?user_id=N). Current usage/quota counters are not affected.
// DELETE /api/v1/traffic/history[?user_id=N]
func (h *Handler) DeleteHistory(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database is not configured"})
		return
	}
	var filter CleanupFilter
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		uid, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || uid == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
			return
		}
		id := uint(uid)
		filter.UserID = &id
	}
	deleted, err := CleanupHistory(h.db, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": deleted})
}

// Connections returns the most recently collected, listener/user-mapped
// connection list.
func (h *Handler) Connections(c *gin.Context) {
	if h.collector == nil {
		c.JSON(http.StatusOK, gin.H{"connections": []ConnectionView{}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"connections": h.collector.CurrentConnections()})
}
