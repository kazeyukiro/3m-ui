package user

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/credentials"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gorm.io/gorm"
)

// BoundCredential returns just the selected user's credential. A scoped
// share must never fall back to another binding or to the listener defaults.
func (s *Service) BoundCredential(userID, listenerID uint) (Credential, error) {
	var u models.ProxyUser
	err := s.db.Joins("JOIN listener_users lu ON lu.proxy_user_id = proxy_users.id AND lu.deleted_at IS NULL").
		Where("lu.listener_id = ? AND proxy_users.id = ?", listenerID, userID).First(&u).Error
	if err != nil {
		return Credential{}, err
	}
	if !IsCredentialActive(u) {
		return Credential{}, gorm.ErrRecordNotFound
	}
	password, err := decryptPassword(u.PasswordEncrypted)
	if err != nil {
		return Credential{}, err
	}
	return Credential{Username: u.Username, Password: password, UUID: u.UUID}, nil
}

func (s *Service) ActiveCredentialsByListener() (map[uint][]Credential, error) {
	return s.activeCredentialsByListener(true)
}

// ExistingCredentialsByListener observes credentials without generating or
// persisting defaults. An empty entry means bindings exist but none is active.
func (s *Service) ExistingCredentialsByListener() (map[uint][]Credential, error) {
	return s.activeCredentialsByListener(false)
}

func (s *Service) activeCredentialsByListener(ensureDefaults bool) (map[uint][]Credential, error) {
	result := make(map[uint][]Credential)
	var listeners []models.Listener
	if err := s.db.Where("enabled = ?", true).Find(&listeners).Error; err != nil {
		return nil, err
	}
	var rows []struct {
		ListenerID  uint
		ProxyUserID uint
	}
	if err := s.db.Model(&models.ListenerUser{}).
		Select("listener_id, proxy_user_id").
		Where("deleted_at IS NULL").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	boundUsers := make(map[uint][]uint)
	userIDSet := make(map[uint]struct{})
	for _, row := range rows {
		boundUsers[row.ListenerID] = append(boundUsers[row.ListenerID], row.ProxyUserID)
		userIDSet[row.ProxyUserID] = struct{}{}
	}
	// Batch-load every bound proxy user in a single query instead of issuing
	// one SELECT per (listener, user) pair. The previous N+1 pattern made
	// ActiveCredentialsByListener scale poorly with the number of bindings
	// and was visible in profiles of config regeneration on large panels.
	userIDs := make([]uint, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	usersByID := make(map[uint]*models.ProxyUser, len(userIDs))
	if len(userIDs) > 0 {
		var users []models.ProxyUser
		if err := s.db.Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return nil, err
		}
		for i := range users {
			usersByID[users[i].ID] = &users[i]
		}
	}
	for _, listener := range listeners {
		if ids, hasBindings := boundUsers[listener.ID]; hasBindings {
			if !ensureDefaults {
				result[listener.ID] = []Credential{}
			}
			for _, userID := range ids {
				u, ok := usersByID[userID]
				if !ok {
					// Binding row referenced a proxy user that no longer exists
					// (soft-deleted or hard-deleted out from under us). Skip it
					// instead of failing the whole regeneration.
					continue
				}
				if !IsCredentialActive(*u) {
					continue
				}
				password, err := decryptPassword(u.PasswordEncrypted)
				if err != nil {
					// Skip this user instead of failing the entire operation.
					// A decrypt failure usually means the credential_key was
					// rotated after this user was created. The user's
					// subscription will fail until their password is reset,
					// but other users' subscriptions should still work.
					continue
				}
				result[listener.ID] = append(result[listener.ID], Credential{
					Username: u.Username,
					Password: password,
					UUID:     u.UUID,
				})
			}
			continue
		}
		before := listener.Config
		if ensureDefaults {
			if err := credentials.EnsureListenerCredentials(&listener); err != nil {
				return nil, fmt.Errorf("prepare listener %q credentials: %w", listener.Name, err)
			}
		}
		if listener.Config != before {
			if err := s.db.Model(&models.Listener{}).Where("id = ?", listener.ID).Update("config", listener.Config).Error; err != nil {
				return nil, fmt.Errorf("save generated credentials for listener %q: %w", listener.Name, err)
			}
		}
		if creds := credentialsFromListenerConfig(listener.Protocol, listener.Config); len(creds) > 0 {
			result[listener.ID] = creds
		}
	}
	return result, nil
}

func credentialsFromListenerConfig(protocol, raw string) []Credential {
	var cfg map[string]interface{}
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &cfg) != nil {
		return nil
	}
	result := []Credential{}
	// TUIC v4 token before users map
	if protocol == "tuic" || protocol == "tuic-v4" || protocol == "tuic-v5" {
		switch tok := cfg["token"].(type) {
		case string:
			if strings.TrimSpace(tok) != "" {
				result = append(result, Credential{Password: strings.TrimSpace(tok)})
			}
		case []interface{}:
			for _, item := range tok {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					result = append(result, Credential{Password: strings.TrimSpace(s)})
				}
			}
		}
		if len(result) > 0 && (protocol == "tuic-v4" || cfg["users"] == nil) {
			return result
		}
	}
	users, ok := cfg["users"]
	if !ok {
		return result
	}
	switch protocol {
	case "anytls", "hysteria2", "mieru", "tuic", "tuic-v4", "tuic-v5":
		if m, ok := users.(map[string]interface{}); ok {
			for username, value := range m {
				result = append(result, Credential{Username: username, Password: fmt.Sprint(value), UUID: username})
			}
		}
	case "shadowsocks":
		// Multi-user Shadowsocks keeps the per-user PSK in `users` and the
		// server PSK in `password`. Keep the username so the subscription
		// builder can emit the real client secret ("serverPSK:userPSK" for
		// 2022 ciphers, the user PSK alone for legacy AEAD).
		if m, ok := users.(map[string]interface{}); ok {
			for username, value := range m {
				result = append(result, Credential{Username: username, Password: fmt.Sprint(value)})
			}
		}
	default:
		if list, ok := users.([]interface{}); ok {
			for _, value := range list {
				row, ok := value.(map[string]interface{})
				if !ok {
					continue
				}
				result = append(result, Credential{Username: fmt.Sprint(row["username"]), Password: fmt.Sprint(row["password"]), UUID: fmt.Sprint(row["uuid"])})
			}
		}
	}
	return result
}
