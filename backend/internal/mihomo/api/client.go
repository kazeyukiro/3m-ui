package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type Client struct {
	BaseURL string
	Secret  string
	HTTP    *http.Client

	secretMu sync.RWMutex
}

func NewClient(baseURL, secret string) *Client {
	return &Client{
		BaseURL: baseURL,
		Secret:  secret,
		HTTP:    &http.Client{Timeout: 5 * time.Second},
	}
}

// SetSecret updates the controller bearer token. The collector uses this to
// follow secret rotations without restarting the scheduler.
func (c *Client) SetSecret(secret string) {
	if c == nil {
		return
	}
	c.secretMu.Lock()
	c.Secret = secret
	c.secretMu.Unlock()
}

func (c *Client) SecretValue() string {
	if c == nil {
		return ""
	}
	c.secretMu.RLock()
	defer c.secretMu.RUnlock()
	return c.Secret
}

func (c *Client) get(path string, out any) error {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	if secret := c.SecretValue(); secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		// Drain the trailing whitespace/newline after the JSON value so
		// net/http can reuse the keep-alive connection instead of opening a
		// new one every 50ms (TIME_WAIT churn).
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("mihomo api returned status %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}
