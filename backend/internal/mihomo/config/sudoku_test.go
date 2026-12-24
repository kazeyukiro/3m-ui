package config

import "testing"

func TestValidateSudokuListenerConfigVersions(t *testing.T) {
	serverPriv := "cXL3h_bODw_Y-JbkH-ZPltVnqIG1zJ1mYIGIktgrSIs"
	userPriv := "d4fxQKJGj107qGADlQJmf3dNA2q9OWGFi4xxkOmJd1g"
	userCred := "ZgytRwLElOEv0wZIEFRBkthY5ln3eSSQPRZoyKM8NGklwm4sGurVNg"

	valid := []map[string]interface{}{
		{"key": "any-v1-key"},
		{"key": "k", "padding-rate": 0.5, "aead-method": "none", "table-type": "prefer_entropy", "custom-table": "xpxvvpvv"},
		{"key": "k", "table-type": "prefer_ascii", "custom-table": "not-valid-but-ascii-ignores-it"},
		{"key": "k", "udp-mode": ""},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userCred, "alias": "a"}}},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userPriv}}, "udp-mode": "force"},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userPriv}}, "udp-mode": "force", "httpmask": map[string]interface{}{"disable": true}, "fallback": "https://example.com"},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userPriv}}, "httpmask": map[string]interface{}{"disable": false}},
	}
	for i, cfg := range valid {
		if err := ValidateSudokuListenerConfig(cfg); err != nil {
			t.Fatalf("valid[%d] rejected: %v", i, err)
		}
	}

	invalid := []map[string]interface{}{
		{},
		{"key": "k", "udp-mode": "on"},
		{"key": "k", "udp-mode": "bogus"},
		{"key": "k", "padding-rate": 1.5},
		{"key": "k", "aead-method": "aes-256-gcm"},
		{"key": "k", "table-type": "up_ascii_down_bogus"},
		{"key": "k", "custom-table": "xxxxpppp"}, // entropy direction default -> invalid
		{"key": "k", "table-type": "prefer_entropy", "custom-tables": []interface{}{"xpxvvpvv", "bad"}},
		{"key": "k", "httpmask": map[string]interface{}{"mode": "bogus"}},
		{"key": "k", "httpmask": map[string]interface{}{"path-root": "a/b"}},
		{"key": "k", "fallback": "127.0.0.1"},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userCred}}, "httpmask": map[string]interface{}{"mode": "legacy"}},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userCred}}, "httpmask": map[string]interface{}{"path-root": "abc"}},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": userCred}}, "udp-mode": "force", "httpmask": map[string]interface{}{"disable": false}},
		{"key": "not-x25519", "users": []interface{}{map[string]interface{}{"key": userCred}}},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": "short"}}},
		{"key": serverPriv, "users": []interface{}{map[string]interface{}{"key": ""}}},
		{"key": "k", "fallback": "http://bad host"},
	}
	for i, cfg := range invalid {
		if err := ValidateSudokuListenerConfig(cfg); err == nil {
			t.Fatalf("invalid[%d] unexpectedly accepted: %#v", i, cfg)
		}
	}
}
