package converter

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kazeyukiro/3m-ui/backend/internal/netutil"
)

const maxExternalSubBytes = 2 << 20 // 2 MiB

// externalSubClient is shared across subscription requests so each pull reuses
// a bounded connection pool instead of allocating an unclosed http.Transport.
var externalSubClient = netutil.NewSafeHTTPClient(8 * time.Second)

// mergeExternalSubscriptionLinks fetches optional Clash/Mihomo YAML URLs and
// appends their proxies into the user subscription document. The HTTP client
// uses the shared SSRF-safe dialer (netutil.NewSafeHTTPClient) so private /
// link-local / cloud-metadata destinations are rejected at dial time and on
// redirect, matching the cluster sync path.
func mergeExternalSubscriptionLinks(rawLinks string, proxies []map[string]interface{}, names []string) ([]map[string]interface{}, []string) {
	for _, line := range strings.Split(rawLinks, "\n") {
		u := strings.TrimSpace(line)
		if u == "" || strings.HasPrefix(u, "#") {
			continue
		}
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Hostname() == "" {
			continue
		}
		if err := netutil.AssertHostAllowed(parsed.Hostname()); err != nil {
			continue
		}
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "3m-ui-external-sub/1.0")
		resp, err := externalSubClient.Do(req)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxExternalSubBytes+1))
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode >= 400 || len(body) > maxExternalSubBytes {
			continue
		}
		var doc map[string]interface{}
		if err := yaml.Unmarshal(body, &doc); err != nil {
			continue
		}
		list, _ := doc["proxies"].([]interface{})
		for i, item := range list {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			name, _ := m["name"].(string)
			if strings.TrimSpace(name) == "" {
				name = fmt.Sprintf("ext-%d", i+1)
				m["name"] = name
			}
			// Avoid colliding with local proxy names.
			base := name
			n := 2
			for containsName(names, name) {
				name = fmt.Sprintf("%s-%d", base, n)
				n++
				m["name"] = name
			}
			proxies = append(proxies, m)
			names = append(names, name)
		}
	}
	return proxies, names
}

func containsName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}
