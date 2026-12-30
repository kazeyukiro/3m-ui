package router

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
)

// registerPanelServerRoutes exposes panel bind/port/public_url for NAT deployments.
func registerPanelServerRoutes(api *gin.RouterGroup, cfg *config.Config) {
	current := func() *config.Config {
		if c := config.Current(); c != nil {
			return c
		}
		return cfg
	}
	api.GET("/system/panel-server", func(c *gin.Context) {
		cur := current()
		if cur == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "config unavailable"})
			return
		}
		path := config.ConfigPath()
		c.JSON(http.StatusOK, gin.H{
			"port":        cur.Server.Port,
			"listen":      cur.Server.Listen,
			"public_url":  cur.Server.PublicURL,
			"config_path": path,
			"hint":        "Changing port/listen writes config.yaml; restart 3m-ui to apply. Env: THREE_M_UI_PORT, THREE_M_UI_LISTEN, THREE_M_UI_PUBLIC_URL.",
			"env": gin.H{
				"port":       []string{"THREE_M_UI_PORT", "PANEL_PORT"},
				"listen":     []string{"THREE_M_UI_LISTEN", "PANEL_LISTEN"},
				"public_url": []string{"THREE_M_UI_PUBLIC_URL", "PUBLIC_URL"},
			},
		})
	})

	api.PUT("/system/panel-server", func(c *gin.Context) {
		cur := current()
		if cur == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "config unavailable"})
			return
		}
		var body struct {
			Port      *int    `json:"port"`
			Listen    *string `json:"listen"`
			PublicURL *string `json:"public_url"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		port := cur.Server.Port
		if body.Port != nil {
			if *body.Port < 1 || *body.Port > 65535 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "port must be 1-65535"})
				return
			}
			port = *body.Port
		}
		listen := cur.Server.Listen
		if body.Listen != nil {
			listen = strings.TrimSpace(*body.Listen)
		}
		publicURL := cur.Server.PublicURL
		setPublic := body.PublicURL != nil
		if setPublic {
			normalized, err := config.NormalizePublicURL(*body.PublicURL, c.Request)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			publicURL = normalized
		}

		path := config.ConfigPath()
		if err := config.UpdateServerFile(path, port, listen, publicURL, setPublic); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// Publish a copy-on-write snapshot atomically; readers never observe a
		// half-mutated Config.
		config.UpdateGlobalServer(port, listen, publicURL, setPublic)
		respPublicURL := publicURL
		if !setPublic {
			respPublicURL = cur.Server.PublicURL
		}

		c.JSON(http.StatusOK, gin.H{
			"status":           "ok",
			"port":             port,
			"listen":           listen,
			"public_url":       respPublicURL,
			"config_path":      path,
			"restart_required": true,
			"message":          "Saved. Restart 3m-ui (systemctl restart 3m-ui / rc-service 3m-ui restart) to apply a new panel port or listen address.",
		})
	})
}
