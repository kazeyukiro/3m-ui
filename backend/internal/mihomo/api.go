package mihomo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ExternalControllerAPI wraps communication with the Mihomo External Controller REST API
type ExternalControllerAPI struct {
	BaseURL string
	Secret  string
	client  *http.Client
}

func NewExternalControllerAPI(baseURL, secret string) *ExternalControllerAPI {
	return &ExternalControllerAPI{
		BaseURL: baseURL,
		Secret:  secret,
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

// GetConfig fetches the current configuration from Mihomo's external API
func (api *ExternalControllerAPI) GetConfig() (string, error) {
	req, err := http.NewRequest("GET", api.BaseURL+"/configs", nil)
	if err != nil {
		return "", err
	}

	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}

	resp, err := api.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status: %s", resp.Status)
	}

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", err
	}

	bytesData, _ := json.MarshalIndent(data, "", "  ")
	return string(bytesData), nil
}

// ReloadConfig sends a PUT request to trigger config reload in Mihomo Core
func (api *ExternalControllerAPI) ReloadConfig(payload map[string]interface{}) error {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PUT", api.BaseURL+"/configs?force=true", bytes.NewBuffer(bodyBytes))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}

	resp, err := api.client.Do(req)
	if err != nil {
		return fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("failed to reload, status: %s", resp.Status)
	}

	return nil
}

// ListRuleProviders GET /providers/rules
func (api *ExternalControllerAPI) ListRuleProviders() (map[string]interface{}, error) {
	req, err := http.NewRequest(http.MethodGet, api.BaseURL+"/providers/rules", nil)
	if err != nil {
		return nil, err
	}
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}
	resp, err := api.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list rule providers: status %s", resp.Status)
	}
	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return data, nil
}

// UpdateRuleProvider PUT /providers/rules/{name} — hot-reload one rule-set (official Clash API).
func (api *ExternalControllerAPI) UpdateRuleProvider(name string) error {
	if name == "" {
		return fmt.Errorf("rule provider name is empty")
	}
	req, err := http.NewRequest(http.MethodPut, api.BaseURL+"/providers/rules/"+url.PathEscape(name), nil)
	if err != nil {
		return err
	}
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}
	// Rule-set download can be slow
	client := *api.client
	client.Timeout = 120 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("update rule provider %q: status %s", name, resp.Status)
	}
	return nil
}

// GetProxyGroup fetches GET /proxies/{name} for a policy group (includes all/now).
func (api *ExternalControllerAPI) GetProxyGroup(name string) (map[string]interface{}, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("group name is empty")
	}
	req, err := http.NewRequest(http.MethodGet, api.BaseURL+"/proxies/"+url.PathEscape(name), nil)
	if err != nil {
		return nil, err
	}
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}
	resp, err := api.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get proxy group %q: status %s", name, resp.Status)
	}
	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return data, nil
}

// SelectProxy switches a select policy group via PUT /proxies/{group} {"name": target}.
func (api *ExternalControllerAPI) SelectProxy(group, target string) error {
	if strings.TrimSpace(group) == "" || strings.TrimSpace(target) == "" {
		return fmt.Errorf("group and target name are required")
	}
	body, _ := json.Marshal(map[string]string{"name": target})
	req, err := http.NewRequest(http.MethodPut, api.BaseURL+"/proxies/"+url.PathEscape(group), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}
	resp, err := api.client.Do(req)
	if err != nil {
		return fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("switch proxy group %q to %q: status %s", group, target, resp.Status)
	}
	return nil
}

// UpdateProxyProvider forces Mihomo to re-download one proxy-provider subscription.
func (api *ExternalControllerAPI) UpdateProxyProvider(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("proxy provider name is empty")
	}
	req, err := http.NewRequest(http.MethodPut, api.BaseURL+"/providers/proxies/"+url.PathEscape(name), nil)
	if err != nil {
		return err
	}
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}
	client := *api.client
	client.Timeout = 120 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("update proxy provider %q: status %s", name, resp.Status)
	}
	return nil
}

// ListProxyProviders fetches GET /providers/proxies (node lists per provider).
func (api *ExternalControllerAPI) ListProxyProviders() (map[string]interface{}, error) {
	req, err := http.NewRequest(http.MethodGet, api.BaseURL+"/providers/proxies", nil)
	if err != nil {
		return nil, err
	}
	if api.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+api.Secret)
	}
	resp, err := api.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mihomo core API offline: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list proxy providers: status %s", resp.Status)
	}
	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return data, nil
}
