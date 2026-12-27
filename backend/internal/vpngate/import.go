package vpngate

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"gorm.io/gorm"
)

// OpenVPNToProxy converts a VPNGate OpenVPN config (base64 or plain text) into a
// native Mihomo `openvpn` proxy entry compatible with openvpn_outbound.go.
func OpenVPNToProxy(encodedB64, name string) (config.ProxyEntry, error) {
	entry := config.ProxyEntry{Name: name, Type: "openvpn", Options: map[string]interface{}{}}
	raw, err := decodeOVPNBytes(encodedB64)
	if err != nil {
		return entry, err
	}
	blocks := map[string]string{}
	kv := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "<") && strings.HasSuffix(line, ">") {
			tag := strings.Trim(line, "<> ")
			if strings.HasPrefix(tag, "/") {
				continue
			}
			var buf []string
			closing := "</" + tag + ">"
			for i++; i < len(lines); i++ {
				l := strings.TrimSpace(lines[i])
				if strings.EqualFold(l, closing) {
					break
				}
				buf = append(buf, lines[i])
			}
			blocks[tag] = strings.TrimSpace(strings.Join(buf, "\n"))
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		key := parts[0]
		val := strings.TrimSpace(strings.TrimPrefix(line, key))
		if _, exists := kv[key]; !exists {
			kv[key] = val // first directive wins (remote, proto, cipher, etc.)
		}
	}

	remote := strings.Fields(kv["remote"])
	if len(remote) < 2 {
		return entry, errors.New("OpenVPN config has no valid remote directive")
	}
	host, port := remote[0], 0
	if _, err := fmt.Sscanf(remote[1], "%d", &port); err != nil || port < 1 || port > 65535 {
		return entry, errors.New("OpenVPN remote port is invalid")
	}
	entry.Server = host
	entry.Port = port

	proto := strings.ToLower(kv["proto"])
	switch proto {
	case "tcp", "tcp-client", "tcp4", "tcp4-client":
		entry.Options["proto"] = proto
	case "udp", "udp4":
		entry.Options["proto"] = proto
	case "":
		entry.Options["proto"] = "tcp"
	default:
		return entry, fmt.Errorf("unsupported OpenVPN proto %q", proto)
	}
	dev := strings.ToLower(kv["dev"])
	if dev == "" {
		dev = "tun"
	}
	if dev != "tun" {
		return entry, fmt.Errorf("OpenVPN dev %q is unsupported (only tun)", dev)
	}
	entry.Options["dev"] = dev
	entry.Options["ca"] = blocks["ca"]
	if cert, key := blocks["cert"], blocks["key"]; cert != "" && key != "" {
		entry.Options["cert"] = cert
		entry.Options["key"] = key
	} else if cert == "" {
		// VPNGate SoftEther servers accept vpn/vpn when password auth is used.
		entry.Options["username"] = "vpn"
		entry.Options["password"] = "vpn"
	}
	if v := strings.ToUpper(kv["cipher"]); v != "" {
		entry.Options["cipher"] = v
	}
	if v := strings.ToUpper(kv["auth"]); v != "" {
		entry.Options["auth"] = v
	}
	if v := strings.TrimSpace(kv["data-ciphers"]); v != "" {
		parts := strings.Split(v, ":")
		list := make([]interface{}, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				list = append(list, strings.ToUpper(p))
			}
		}
		if len(list) > 0 {
			entry.Options["data-ciphers"] = list
		}
	}
	if v := strings.ToUpper(strings.TrimSpace(kv["data-ciphers-fallback"])); v != "" {
		entry.Options["data-ciphers-fallback"] = v
	}
	if v := strings.TrimSpace(kv["key-direction"]); v != "" {
		entry.Options["key-direction"] = v
	}
	if v := blocks["tls-auth"]; v != "" {
		entry.Options["tls-auth"] = v
		if kd, ok := entry.Options["key-direction"]; !ok || kd == "" {
			entry.Options["key-direction"] = "1"
		}
	}
	if v := blocks["tls-crypt"]; v != "" {
		entry.Options["tls-crypt"] = v
	}
	return entry, nil
}

func decodeOVPNBytes(s string) ([]byte, error) {
	trimmed := strings.TrimSpace(s)
	if strings.Contains(trimmed, "remote ") || strings.Contains(trimmed, "<ca>") {
		return []byte(trimmed), nil
	}
	compact := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, trimmed)
	b, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return nil, fmt.Errorf("decode OpenVPN base64: %w", err)
	}
	return b, nil
}

var unsafeNameChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func candidateName(s ServerSummary) string {
	cc := strings.ToLower(strings.TrimSpace(s.CountryShort))
	if cc == "" {
		cc = "xx"
	}
	base := "vpngate-" + cc + "-" + strings.ReplaceAll(s.IP, ".", "-")
	base = unsafeNameChars.ReplaceAllString(base, "-")
	if len(base) > 56 {
		base = base[:56]
	}
	return base
}

// ImportRequest selects VPNGate servers to save as panel server outbounds.
type ImportRequest struct {
	IPs     []string `json:"ips"`
	Country string   `json:"country"`
	ISP     string   `json:"isp"`
	Keyword string   `json:"keyword"`
	Count   int      `json:"count"`
}

type ImportFailure struct {
	IP    string `json:"ip"`
	Error string `json:"error"`
}

type ImportResult struct {
	Created []string        `json:"created"`
	Failed  []ImportFailure `json:"failed,omitempty"`
	Count   int             `json:"count"`
	Message string          `json:"message,omitempty"`
}

// Import creates server outbounds via the panel's own SaveServerOutbound so
// name-collision and OpenVPN option validation rules are shared, not copied.
func Import(ctx context.Context, db *gorm.DB, svc *Service, req ImportRequest) (ImportResult, error) {
	var res ImportResult
	if db == nil {
		return res, errors.New("database is not initialized")
	}
	var entries []Entry
	if len(req.IPs) > 0 {
		if len(req.IPs) > 20 {
			return res, errors.New("at most 20 VPNGate nodes can be imported per batch")
		}
		found, err := svc.LookupByIPs(ctx, req.IPs)
		if err != nil {
			return res, err
		}
		entries = found
	} else {
		if strings.TrimSpace(req.Country) == "" && strings.TrimSpace(req.ISP) == "" && strings.TrimSpace(req.Keyword) == "" {
			return res, errors.New("provide ips or a country/isp/keyword filter")
		}
		entries = svc.FilterEntries(ctx, ListQuery{Country: req.Country, ISP: req.ISP, Keyword: req.Keyword, Limit: req.Count})
	}
	if len(entries) == 0 {
		return res, errors.New("no matching VPNGate servers found to import")
	}

	sr, err := config.GetServerRouting(db)
	if err != nil {
		return res, err
	}
	taken := map[string]bool{}
	for _, p := range sr.Proxies {
		taken[p.Name] = true
	}
	for _, g := range sr.Groups {
		taken[g.Name] = true
	}
	res.Created = []string{}
	for _, e := range entries {
		base := candidateName(e.Summary)
		name := base
		for i := 2; taken[name]; i++ {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		proxy, err := OpenVPNToProxy(e.OvpnB64, name)
		if err != nil {
			res.Failed = append(res.Failed, ImportFailure{IP: e.Summary.IP, Error: err.Error()})
			continue
		}
		// OpenVPN configs use `remote` (domain or IP); display server IP if host
		// is an IP so endpoint matches the filtered record.
		if proxy.Server == "" {
			proxy.Server = e.Summary.IP
		}
		if err := config.SaveServerOutbound(db, "", config.ServerOutbound{Proxy: proxy, Enabled: true}); err != nil {
			res.Failed = append(res.Failed, ImportFailure{IP: e.Summary.IP, Error: err.Error()})
			continue
		}
		taken[name] = true
		res.Created = append(res.Created, name)
	}
	res.Count = len(res.Created)
	if res.Count > 0 {
		res.Message = "outbounds saved to server-routing; click Apply in the panel to push them to Mihomo"
	}
	return res, nil
}

// RegisterRoutes mounts VPNGate endpoints beneath an authenticated router group.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, svc *Service) {
	if svc == nil {
		svc = NewService()
	}
	rg.GET("/servers", func(c *gin.Context) {
		limit := 200
		if v := strings.TrimSpace(c.Query("limit")); v != "" {
			if n, err := parsePositiveInt(v); err == nil {
				limit = n
			}
		}
		res, err := svc.List(c.Request.Context(), ListQuery{
			Country: c.Query("country"),
			ISP:     c.Query("isp"),
			Keyword: c.Query("keyword"),
			Refresh: c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true"),
			Limit:   limit,
		})
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	rg.POST("/import", func(c *gin.Context) {
		var req ImportRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
			return
		}
		res, err := Import(c.Request.Context(), db, svc, req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if res.Count == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "no VPNGate outbound could be imported", "result": res})
			return
		}
		c.JSON(http.StatusOK, res)
	})
}

func parsePositiveInt(s string) (int, error) {
	n := 0
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, errors.New("not an integer")
		}
		n = n*10 + int(ch-'0')
		if n > 100000 {
			return 0, errors.New("too large")
		}
	}
	if n <= 0 {
		return 0, errors.New("must be positive")
	}
	return n, nil
}
