package onboard

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler exposes the one-click node endpoint.
type Handler struct {
	svc *Service
}

// NewHandler constructs the HTTP handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes mounts the endpoint next to the existing /nodes routes.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.POST("/one-click", h.CreateOneClick)
}

// CreateOneClick creates the inbound, a bound proxy user, and subscription
// links in one request.
func (h *Handler) CreateOneClick(c *gin.Context) {
	var in Input
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := h.svc.Create(in, c.Request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, res)
}
