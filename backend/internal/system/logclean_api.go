package system

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/logclean"
)

// WithLogCleaner attaches the log cleanup manager used by the log cleanup
// endpoints.
func (h *Handler) WithLogCleaner(m *logclean.Manager) *Handler {
	h.logCleaner = m
	return h
}

func (h *Handler) logCleanerOrFail(c *gin.Context) *logclean.Manager {
	if h.logCleaner == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "log cleanup is not available"})
		return nil
	}
	return h.logCleaner
}

// GetLogCleanup returns the cleanup policy and current log sizes.
func (h *Handler) GetLogCleanup(c *gin.Context) {
	m := h.logCleanerOrFail(c)
	if m == nil {
		return
	}
	c.JSON(http.StatusOK, m.Status())
}

// ClearLogs empties the panel and Mihomo log buffers and truncates the
// service log file when one exists.
func (h *Handler) ClearLogs(c *gin.Context) {
	m := h.logCleanerOrFail(c)
	if m == nil {
		return
	}
	c.JSON(http.StatusOK, m.Clear("panel"))
}

// UpdateLogCleanup stores the automatic cleanup policy.
func (h *Handler) UpdateLogCleanup(c *gin.Context) {
	m := h.logCleanerOrFail(c)
	if m == nil {
		return
	}
	var body struct {
		RetentionDays *int `json:"retention_days"`
		MaxSizeMB     *int `json:"max_size_mb"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.RetentionDays == nil || body.MaxSizeMB == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "retention_days and max_size_mb are required"})
		return
	}
	s := logclean.Settings{RetentionDays: *body.RetentionDays, MaxSizeMB: *body.MaxSizeMB}
	if err := logclean.SaveSettings(h.db, s); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, m.Status())
}
