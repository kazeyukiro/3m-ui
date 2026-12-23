// Package onboard provides the one-click "complete node" flow aimed at
// first-time operators: it creates the inbound, a dedicated proxy user bound
// to that inbound, and returns ready-to-import subscription links.
package onboard

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/listener"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

// WarningPublicHostPrivate tells the caller that the generated subscription
// host is loopback/private, so a phone or laptop outside this machine cannot
// reach it. The value is a stable code; the UI owns the localized wording.
const WarningPublicHostPrivate = "public_host_private"

// Service orchestrates listener + proxy-user creation for the one-click flow.
type Service struct {
	db    *gorm.DB
	ln    *listener.Service
	users *user.Service
}

// NewService wires the dependencies. Any nil dependency makes the feature
// unavailable rather than partially working.
func NewService(db *gorm.DB, ln *listener.Service, users *user.Service) *Service {
	return &Service{db: db, ln: ln, users: users}
}

// Input is the minimal request body. Protocol defaults to VLESS+REALITY and
// name is generated from the protocol plus a short random suffix.
type Input struct {
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
}

// Result carries everything the UI needs to show a working node immediately.
type Result struct {
	Listener     *models.Listener  `json:"listener"`
	User         user.SafeUser     `json:"user"`
	Username     string            `json:"username"`
	Password     string            `json:"password"`
	UUID         string            `json:"uuid"`
	Subscription string            `json:"subscription"`
	Links        map[string]string `json:"links"`
	Warnings     []string          `json:"warnings"`
}

// Create builds a complete, importable node in three steps and compensates
// earlier steps when a later one fails, so a retry never leaves orphan rows.
func (s *Service) Create(in Input, req *http.Request) (*Result, error) {
	if s == nil || s.db == nil || s.ln == nil || s.users == nil {
		return nil, errors.New("one-click creation is unavailable")
	}

	protocol := strings.ToLower(strings.TrimSpace(in.Protocol))
	if protocol == "" {
		protocol = "vless"
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		generated, err := s.uniqueListenerName(protocol)
		if err != nil {
			return nil, err
		}
		name = generated
	} else {
		available, err := s.availableListenerName(name)
		if err != nil {
			return nil, err
		}
		name = available
	}

	created, err := s.ln.QuickCreate(listener.QuickCreateInput{Name: name, Protocol: protocol})
	if err != nil {
		return nil, err
	}
	rollback := func() {
		if delErr := s.ln.Delete(created.ID); delErr != nil {
			// Keep the original failure as the returned error; the panel log
			// still shows that compensation did not finish.
			log.Printf("one-click: rollback listener %d failed: %v", created.ID, delErr)
		}
	}

	username, err := s.uniqueUsername(created.Name)
	if err != nil {
		rollback()
		return nil, err
	}
	account, err := s.users.QuickCreate(user.QuickCreateInput{
		Username: username,
		Remark:   "one-click " + protocol,
	})
	if err != nil {
		rollback()
		return nil, fmt.Errorf("create proxy user: %w", err)
	}
	if err := s.users.BindListeners(account.User.ID, []uint{created.ID}); err != nil {
		_ = s.users.Delete(account.User.ID)
		rollback()
		return nil, fmt.Errorf("bind proxy user: %w", err)
	}

	token, err := s.users.EnsureSubToken(account.User.ID)
	if err != nil {
		_ = s.users.Delete(account.User.ID)
		rollback()
		return nil, fmt.Errorf("create subscription token: %w", err)
	}

	links := s.buildLinks(req, token)
	result := &Result{
		Listener:     created,
		User:         account.User,
		Username:     account.User.Username,
		Password:     account.Password,
		UUID:         account.UUID,
		Subscription: links["mihomo"],
		Links:        links,
	}
	if w := subscriptionHostWarning(links["mihomo"]); w != "" {
		result.Warnings = append(result.Warnings, w)
	}
	return result, nil
}

// buildLinks mirrors the Share page formats so a beginner can pick the client
// they actually use instead of guessing what "subscription" means.
func (s *Service) buildLinks(req *http.Request, token string) map[string]string {
	cfg := config.GlobalConfig
	targets := []string{"mihomo", "clash", "singbox", "v2ray", "loon", "surge", "quanx", "shadowrocket"}
	links := make(map[string]string, len(targets))
	for _, target := range targets {
		if target == "mihomo" {
			links[target] = config.GetSubscriptionURL(cfg, req, token, "")
			continue
		}
		links[target] = config.GetSubscriptionURL(cfg, req, token, target)
	}
	return links
}

// uniqueListenerName produces protocol-xxxx and checks both live and
// soft-deleted rows, because the unique index covers deleted rows too.
func (s *Service) uniqueListenerName(protocol string) (string, error) {
	for attempt := 0; attempt < 8; attempt++ {
		buf := make([]byte, 2)
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("generate node name: %w", err)
		}
		name := protocol + "-" + hex.EncodeToString(buf)
		var count int64
		if err := s.db.Unscoped().Model(&models.Listener{}).Where("name = ?", name).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return name, nil
		}
	}
	return "", errors.New("could not allocate a unique node name")
}

// availableListenerName appends -2, -3, … when the requested name is taken,
// so a beginner who types a name they already used still gets a node instead
// of an error. Soft-deleted rows are excluded: the listener service reclaims
// those names on create.
func (s *Service) availableListenerName(base string) (string, error) {
	for attempt := 0; attempt < 8; attempt++ {
		candidate := base
		if attempt > 0 {
			candidate = fmt.Sprintf("%s-%d", base, attempt+1)
		}
		var count int64
		if err := s.db.Model(&models.Listener{}).Where("name = ?", candidate).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", errors.New("could not allocate a unique node name")
}

// uniqueUsername keeps the proxy account readable (same stem as the node)
// while avoiding the unique index on proxy_users.username.
func (s *Service) uniqueUsername(base string) (string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "node"
	}
	for attempt := 0; attempt < 8; attempt++ {
		candidate := base
		if attempt > 0 {
			candidate = fmt.Sprintf("%s-%d", base, attempt+1)
		}
		var count int64
		if err := s.db.Unscoped().Model(&models.ProxyUser{}).Where("username = ?", candidate).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", errors.New("could not allocate a unique username")
}

// subscriptionHostWarning inspects the public subscription URL and reports a
// host that only resolves on the server itself.
func subscriptionHostWarning(sub string) string {
	u, err := url.Parse(strings.TrimSpace(sub))
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return ""
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return WarningPublicHostPrivate
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
			return WarningPublicHostPrivate
		}
	}
	return ""
}
