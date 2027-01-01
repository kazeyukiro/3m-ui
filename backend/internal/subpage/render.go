package subpage

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kazeyukiro/3m-ui/backend/internal/converter"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/skip2/go-qrcode"
	"gorm.io/gorm"
)

const (
	settingKeyThemeDir = "sub_theme_dir"
	settingKeyTitle    = "sub_title"
	settingKeySupport  = "sub_support_url"
	settingKeyAnnounce = "sub_announce"
	settingKeyNotices  = "sub_notices"
	settingKeyWebPage  = "sub_web_page_url"
	settingKeyUpdates  = "sub_updates"
	settingKeyEncrypt  = "sub_encrypt"
)

// Notice size caps. The notice list is operator-authored panel content, but a
// textarea paste should never be able to bloat every subscription response.
const (
	maxNotices        = 20
	maxNoticeDateLen  = 24
	maxNoticeTitleLen = 120
	maxNoticeDescLen  = 500
)

// ViewModel is the data passed to custom / built-in subscription HTML templates
// (custom subscription page theme).
// URIItem is one share link shown on the subscription HTML page.
type URIItem struct {
	Protocol string
	URI      string
	// Name is the human label carried in the URI fragment (e.g. "#HK-01"),
	// URL-decoded. Empty when the link has no fragment.
	Name string
	// Meta is a short transport/security label derived from the URI query
	// (e.g. "gRPC · TLS"). Empty when nothing can be derived.
	Meta string
	// ProtocolKey is a stable lowercase protocol id for CSS styling
	// (vless / vmess / trojan / hy2 / ss / tuic / wg / …).
	ProtocolKey string
	// Index is the 1-based position of the node in the list.
	Index int
	// YAML is the node's actual Mihomo configuration when the node has no
	// share link. URI is empty in that case.
	YAML string
	// NoShareLink marks a node that can only be imported through the
	// configuration subscriptions.
	NoShareLink bool
}

// NoticeItem is one announcement rendered in the dedicated notice block of the
// subscription page. Date is free-form (e.g. "09-15"); pinned items render
// expanded by default and carry a "置顶" tag.
type NoticeItem struct {
	Date   string `json:"date"`
	Title  string `json:"title"`
	Desc   string `json:"desc"`
	Pinned bool   `json:"pinned"`
}

type ViewModel struct {
	Username      string
	Remark        string
	Enabled       bool
	Online        bool
	TrafficUsed   int64
	TrafficLimit  int64
	UploadBytes   int64
	DownloadBytes int64
	TrafficUsedH  string
	TrafficLimitH string
	TrafficPct    float64 // 0–100 for progress bar; 0 when unlimited / unknown
	ExpireTime    string
	IPLimit       int
	SubURL        string
	SubV2RayURL   string
	SubTitle      string
	SubSupportURL string
	Announce      string
	// PageTitle is the hero/brand title: the operator's sub_title when
	// customized, otherwise the built-in "3m-ui 订阅".
	PageTitle string
	IsOnline  bool
	Links     []string
	URIItems  []URIItem
	// SubQRDataURI is a data:image/png;base64,... QR of SubURL, generated locally (no external API).
	// template.URL prevents html/template from percent-encoding the base64 payload in src="...".
	SubQRDataURI template.URL
	// ---- Fields below were added for the mobile-first page redesign.
	// They are additive only: custom themes built on older ViewModels keep working.
	RemainBytesH   string // remaining traffic; "" when unlimited
	IsUnlimited    bool   // traffic limit not set
	UploadBytesH   string
	DownloadBytesH string
	HasExpiry      bool // ExpireTime is set
	IsExpired      bool // ExpireTime is in the past
	DaysLeft       int  // whole days until expiry; <= 0 when expired
	NodeCount      int  // number of nodes listed on the page
	Notices        []NoticeItem
	// ClashDeepLink / SingboxDeepLink are app deep links with the subscription
	// URL pre-encoded (clash://install-config?url=…, sing-box://import-remote?url=…).
	ClashDeepLink   template.URL
	SingboxDeepLink template.URL
	// SubShadowrocketURL / ShadowrocketDeepLink target Shadowrocket's native
	// Clash/Mihomo YAML subscription and shadowrocket://add/{url} one-tap import.
	SubShadowrocketURL   string
	ShadowrocketDeepLink template.URL
	HasShadowrocketLinks bool
	// HistoryURL is the subscription-token-authenticated traffic history API
	// endpoint (GET {HistoryURL}?range=24h&interval=auto) exposed for custom
	// subscription templates and used by the built-in chart.
	HistoryURL string
}

// Settings holds subscription page branding options stored in PanelSetting.
type Settings struct {
	ThemeDir    string `json:"theme_dir"`
	Title       string `json:"title"`
	SupportURL  string `json:"support_url"`
	Announce    string `json:"announce"`
	WebPageURL  string `json:"web_page_url"`
	UpdateHours int    `json:"update_hours"` // Profile-Update-Interval
	Encrypt     bool   `json:"encrypt"`      // base64-encode raw URI list
	// Notices is the raw editor text for the dedicated notice block: one
	// notice per line, "[*]date|title|desc" ("*" prefix = pinned, "#" = comment).
	Notices string `json:"notices"`
}

func LoadPageSettings(db *gorm.DB) Settings {
	s := Settings{Title: "3m-ui Subscription", UpdateHours: 12, Encrypt: true}
	if db == nil {
		return s
	}
	s.ThemeDir = getSetting(db, settingKeyThemeDir)
	if t := getSetting(db, settingKeyTitle); t != "" {
		s.Title = t
	}
	s.SupportURL = getSetting(db, settingKeySupport)
	s.Announce = getSetting(db, settingKeyAnnounce)
	s.Notices = getSetting(db, settingKeyNotices)
	s.WebPageURL = getSetting(db, settingKeyWebPage)
	if v := getSetting(db, settingKeyUpdates); v != "" {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil && n > 0 {
			s.UpdateHours = n
		}
	}
	if v := getSetting(db, settingKeyEncrypt); v != "" {
		s.Encrypt = v == "1" || strings.EqualFold(v, "true")
	}
	return s
}

func SavePageSettings(db *gorm.DB, s Settings) error {
	if db == nil {
		return fmt.Errorf("database is not configured")
	}
	if s.UpdateHours <= 0 {
		s.UpdateHours = 12
	}
	enc := "true"
	if !s.Encrypt {
		enc = "false"
	}
	themeDir := sanitizeThemeDir(s.ThemeDir)
	if strings.TrimSpace(s.ThemeDir) != "" && themeDir == "" {
		return fmt.Errorf("theme_dir must be empty or under an allowed theme root")
	}
	for _, kv := range []struct{ k, v string }{
		{settingKeyThemeDir, themeDir},
		{settingKeyTitle, strings.TrimSpace(s.Title)},
		{settingKeySupport, strings.TrimSpace(s.SupportURL)},
		{settingKeyAnnounce, strings.TrimSpace(s.Announce)},
		{settingKeyNotices, formatNotices(parseNotices(s.Notices))},
		{settingKeyWebPage, strings.TrimSpace(s.WebPageURL)},
		{settingKeyUpdates, fmt.Sprintf("%d", s.UpdateHours)},
		{settingKeyEncrypt, enc},
	} {
		if err := upsertSetting(db, kv.k, kv.v); err != nil {
			return err
		}
	}
	return nil
}

func getSetting(db *gorm.DB, key string) string {
	var row models.PanelSetting
	if err := db.Where("key = ?", key).First(&row).Error; err != nil {
		return ""
	}
	return row.Value
}

func upsertSetting(db *gorm.DB, key, value string) error {
	var row models.PanelSetting
	err := db.Where("key = ?", key).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.Create(&models.PanelSetting{Key: key, Value: value}).Error
	}
	if err != nil {
		return err
	}
	row.Value = value
	return db.Save(&row).Error
}

// RenderHTML renders the subscription information page for a proxy user.
func RenderHTML(db *gorm.DB, pu models.ProxyUser, subBase string, links []string) ([]byte, error) {
	return renderHTML(db, pu, subBase, links, nil, false)
}

// RenderHTMLWithNodes renders the page with the complete node list of the
// user's subscription, including nodes that have no share-link form.
func RenderHTMLWithNodes(db *gorm.DB, pu models.ProxyUser, subBase string, nodes []converter.PageNode) ([]byte, error) {
	links := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n.URI != "" {
			links = append(links, n.URI)
		}
	}
	return renderHTML(db, pu, subBase, links, nodes, true)
}

func renderHTML(db *gorm.DB, pu models.ProxyUser, subBase string, links []string, nodes []converter.PageNode, full bool) ([]byte, error) {
	page := LoadPageSettings(db)
	expire := ""
	if !pu.ExpireTime.IsZero() {
		expire = pu.ExpireTime.UTC().Format(time.RFC3339)
	}
	base := strings.TrimSuffix(subBase, "/")
	pct := 0.0
	if pu.TrafficLimit > 0 {
		pct = float64(pu.TrafficUsed) * 100 / float64(pu.TrafficLimit)
		if pct > 100 {
			pct = 100
		}
		if pct < 0 {
			pct = 0
		}
	}
	uriItems := make([]URIItem, 0, len(links))
	itemForLink := func(link string, index int) URIItem {
		return URIItem{
			Protocol:    protocolLabel(link),
			URI:         link,
			Name:        uriFragmentName(link),
			Meta:        uriMeta(link),
			ProtocolKey: protocolKey(link),
			Index:       index,
		}
	}
	if full {
		for i, n := range nodes {
			if n.URI != "" {
				uriItems = append(uriItems, itemForLink(n.URI, i+1))
				continue
			}
			typ := strings.ToLower(strings.TrimSpace(n.Type))
			synthetic := typ + "://node"
			label, key := protocolLabel(synthetic), protocolKey(synthetic)
			if typ == "" {
				label, key = "YAML", "other"
			}
			uriItems = append(uriItems, URIItem{
				Protocol:    label,
				Name:        n.Name,
				Meta:        n.Meta,
				ProtocolKey: key,
				Index:       i + 1,
				YAML:        n.YAML,
				NoShareLink: true,
			})
		}
	} else {
		for i, link := range links {
			uriItems = append(uriItems, itemForLink(link, i+1))
		}
	}
	unlimited := pu.TrafficLimit <= 0
	remain := ""
	if !unlimited {
		r := pu.TrafficLimit - pu.TrafficUsed
		if r < 0 {
			r = 0
		}
		remain = formatBytes(r)
	}
	hasExpiry := !pu.ExpireTime.IsZero()
	daysLeft, isExpired := 0, false
	if hasExpiry {
		daysLeft = int(time.Until(pu.ExpireTime).Hours() / 24)
		isExpired = !pu.ExpireTime.After(time.Now())
	}
	notices := parseNotices(page.Notices)
	if len(notices) == 0 {
		// Legacy fallback: a bare announce string renders as one pinned notice.
		if an := strings.TrimSpace(page.Announce); an != "" {
			notices = []NoticeItem{{Title: clipField(an, maxNoticeTitleLen), Pinned: true}}
		}
	}
	pageTitle := strings.TrimSpace(page.Title)
	if pageTitle == "" || pageTitle == "3m-ui Subscription" {
		pageTitle = "3m-ui 订阅"
	}
	vm := ViewModel{
		Username:      pu.Username,
		Remark:        pu.Remark,
		Enabled:       pu.Enabled,
		Online:        pu.Online,
		TrafficUsed:   pu.TrafficUsed,
		TrafficLimit:  pu.TrafficLimit,
		UploadBytes:   pu.UploadBytes,
		DownloadBytes: pu.DownloadBytes,
		TrafficUsedH:  formatBytes(pu.TrafficUsed),
		TrafficLimitH: formatBytesLimit(pu.TrafficLimit),
		TrafficPct:    pct,
		ExpireTime:    expire,
		IPLimit:       pu.IPLimit,
		SubURL:        base,
		SubV2RayURL:   base + "?target=v2ray",
		SubTitle:      page.Title,
		PageTitle:     pageTitle,
		SubSupportURL: page.SupportURL,
		Announce:      page.Announce,
		IsOnline:      pu.Online,
		Links:         links,
		URIItems:      uriItems,
		SubQRDataURI:  localSubQRDataURI(base),
		// Mobile-first redesign additions.
		RemainBytesH:         remain,
		IsUnlimited:          unlimited,
		UploadBytesH:         formatBytes(pu.UploadBytes),
		DownloadBytesH:       formatBytes(pu.DownloadBytes),
		HasExpiry:            hasExpiry,
		IsExpired:            isExpired,
		DaysLeft:             daysLeft,
		NodeCount:            len(uriItems),
		Notices:              notices,
		ClashDeepLink:        template.URL("clash://install-config?url=" + url.QueryEscape(base+"?target=clash")),
		SingboxDeepLink:      template.URL("sing-box://import-remote?url=" + url.QueryEscape(base+"?target=singbox")),
		SubShadowrocketURL:   base + "?target=shadowrocket",
		ShadowrocketDeepLink: template.URL("shadowrocket://add/" + url.QueryEscape(base+"?target=shadowrocket")),
		HasShadowrocketLinks: converter.HasUserShadowrocketNodes(db, pu),
		HistoryURL:           base + "/traffic/history",
	}

	tpl, err := loadTemplate(page.ThemeDir)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vm); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// allowedThemeRoots enumerates the directories under which a custom subscription
// page theme may live. Path-traversal outside these roots is rejected so an
// attacker (or hijacked admin session) cannot point the HTML template loader at
// arbitrary files on the host (e.g. /etc/passwd, database files).
var allowedThemeRoots = []string{
	"/var/lib/3m-ui/themes",
	"/etc/3m-ui/themes",
	"/usr/local/share/3m-ui/themes",
}

// sanitizeThemeDir returns the cleaned absolute theme directory if it lives
// under one of the allowed roots, otherwise the empty string. An empty input
// is allowed (falls back to the built-in default template).
func sanitizeThemeDir(themeDir string) string {
	themeDir = strings.TrimSpace(themeDir)
	if themeDir == "" {
		return ""
	}
	clean := filepath.Clean(themeDir)
	if !filepath.IsAbs(clean) {
		return ""
	}
	for _, root := range allowedThemeRoots {
		rel, err := filepath.Rel(root, clean)
		if err != nil {
			continue
		}
		if rel == "." {
			return clean
		}
		if !strings.HasPrefix(rel, "..") && !strings.Contains(rel, string(filepath.Separator)+"..") {
			return clean
		}
	}
	return ""
}

func loadTemplate(themeDir string) (*template.Template, error) {
	themeDir = sanitizeThemeDir(themeDir)
	if themeDir != "" {
		for _, name := range []string{"index.html", "sub.html"} {
			path := filepath.Join(themeDir, name)
			if st, err := os.Stat(path); err == nil && !st.IsDir() {
				return template.ParseFiles(path)
			}
		}
	}
	return template.New("sub").Parse(defaultHTML)
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func formatBytesLimit(n int64) string {
	if n <= 0 {
		return "∞"
	}
	return formatBytes(n)
}

// localSubQRDataURI encodes the subscription URL as a PNG data-URI using an
// in-process QR library — no third-party HTTP API.
func localSubQRDataURI(subURL string) template.URL {
	subURL = strings.TrimSpace(subURL)
	if subURL == "" {
		return ""
	}
	// Medium is denser; Long is safer for longer public_url paths.
	png, err := qrcode.Encode(subURL, qrcode.Medium, 256)
	if err != nil || len(png) == 0 {
		return ""
	}
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png))
}

// parseNotices decodes the operator-authored notice editor text into items.
// Line format: "[*]date|title|desc" — "*" prefix marks a pinned notice, "#"
// starts a comment line, blank lines are ignored. Values are length-capped so
// a stray paste cannot bloat every subscription response.
func parseNotices(raw string) []NoticeItem {
	var out []NoticeItem
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pinned := false
		if strings.HasPrefix(line, "*") {
			pinned = true
			line = strings.TrimSpace(line[1:])
		}
		parts := strings.SplitN(line, "|", 3)
		it := NoticeItem{Pinned: pinned}
		switch len(parts) {
		case 3:
			it.Date, it.Title, it.Desc = parts[0], parts[1], parts[2]
		case 2:
			it.Date, it.Title = parts[0], parts[1]
		default:
			it.Title = parts[0]
		}
		it.Date = clipField(it.Date, maxNoticeDateLen)
		it.Title = clipField(it.Title, maxNoticeTitleLen)
		it.Desc = clipField(it.Desc, maxNoticeDescLen)
		if it.Title == "" && it.Desc == "" {
			continue
		}
		if it.Title == "" {
			it.Title, it.Desc = it.Desc, ""
		}
		out = append(out, it)
		if len(out) >= maxNotices {
			break
		}
	}
	return out
}

// formatNotices is the inverse of parseNotices (canonical editor text).
func formatNotices(items []NoticeItem) string {
	var lines []string
	for _, it := range items {
		it.Date = clipField(it.Date, maxNoticeDateLen)
		it.Title = clipField(it.Title, maxNoticeTitleLen)
		it.Desc = clipField(it.Desc, maxNoticeDescLen)
		if it.Title == "" && it.Desc == "" {
			continue
		}
		if it.Title == "" {
			it.Title, it.Desc = it.Desc, ""
		}
		var b strings.Builder
		if it.Pinned {
			b.WriteString("*")
		}
		b.WriteString(it.Date)
		b.WriteString("|")
		b.WriteString(it.Title)
		if it.Desc != "" {
			b.WriteString("|")
			b.WriteString(it.Desc)
		}
		lines = append(lines, b.String())
		if len(lines) >= maxNotices {
			break
		}
	}
	return strings.Join(lines, "\n")
}

// clipField trims, collapses newlines (they would break the line format) and
// caps the length of one notice field on rune boundaries.
func clipField(s string, max int) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// uriFragmentName extracts the human label from a share link fragment
// (e.g. "vless://…#HK-01" → "HK-01").
func uriFragmentName(uri string) string {
	if i := strings.Index(uri, "#"); i >= 0 && i+1 < len(uri) {
		frag := uri[i+1:]
		if decoded, err := url.QueryUnescape(frag); err == nil {
			return strings.TrimSpace(decoded)
		}
		return strings.TrimSpace(frag)
	}
	return ""
}

// uriMeta derives a short transport · security label from a share link query
// (e.g. "gRPC · TLS"). Returns "" when nothing can be derived.
func uriMeta(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "hysteria2", "hy2", "hysteria", "tuic":
		return "QUIC"
	case "anytls":
		return "TLS"
	case "wireguard":
		return "WireGuard"
	}
	q := u.Query()
	transport := strings.ToLower(q.Get("type"))
	security := strings.ToLower(q.Get("security"))
	label := ""
	switch transport {
	case "grpc":
		label = "gRPC"
	case "ws", "websocket":
		label = "WebSocket"
	case "http", "h2":
		label = "HTTP/2"
	case "httpupgrade":
		label = "HTTPUpgrade"
	case "quic":
		label = "QUIC"
	case "xhttp", "splithttp":
		label = "XHTTP"
	case "tcp":
		label = "TCP"
	case "kcp":
		label = "mKCP"
	}
	if security != "" && security != "none" && security != "allowInsecure" {
		sec := strings.ToUpper(security)
		if sec == "REALITY" {
			sec = "REALITY"
		}
		if label != "" {
			label += " · " + sec
		} else {
			label = sec
		}
	}
	return label
}

// protocolKey maps a share-link scheme to a stable lowercase id for CSS.
func protocolKey(uri string) string {
	uri = strings.TrimSpace(uri)
	if i := strings.Index(uri, "://"); i > 0 {
		switch strings.ToLower(uri[:i]) {
		case "hysteria2", "hy2":
			return "hy2"
		case "hysteria":
			return "hysteria"
		case "vmess":
			return "vmess"
		case "vless":
			return "vless"
		case "trojan":
			return "trojan"
		case "ss", "shadowsocks":
			return "ss"
		case "tuic":
			return "tuic"
		case "wireguard":
			return "wg"
		case "anytls":
			return "anytls"
		case "snell":
			return "snell"
		case "mieru":
			return "mieru"
		}
	}
	return "other"
}

func protocolLabel(uri string) string {
	uri = strings.TrimSpace(uri)
	if i := strings.Index(uri, "://"); i > 0 {
		scheme := strings.ToLower(uri[:i])
		switch scheme {
		case "hysteria2", "hy2":
			return "HY2"
		case "hysteria":
			return "HY"
		case "anytls":
			return "AnyTLS"
		case "ss", "shadowsocks":
			return "SS"
		case "vmess":
			return "VMess"
		case "vless":
			return "VLESS"
		case "trojan":
			return "Trojan"
		case "tuic":
			return "TUIC"
		case "wireguard":
			return "WG"
		case "snell":
			return "Snell"
		case "mieru":
			return "Mieru"
		default:
			if len(scheme) > 10 {
				scheme = scheme[:10]
			}
			return strings.ToUpper(scheme)
		}
	}
	return "URI"
}

// DefaultTemplate returns the built-in HTML for documentation / preview.
func DefaultTemplate() string {
	return defaultHTML
}

const defaultHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
  <meta name="format-detection" content="telephone=no">
  <meta name="referrer" content="no-referrer">
  <meta name="color-scheme" content="light dark">
  <title>{{if .SubTitle}}{{.SubTitle}}{{else}}3m-ui Subscription{{end}}</title>
  <script>
  (function () {
    var pref = "auto";
    try {
      var saved = localStorage.getItem("3m-ui-sub-theme");
      if (saved === "light" || saved === "dark") pref = saved;
    } catch (e) {}
    var root = document.documentElement;
    root.setAttribute("data-theme-pref", pref);
    if (pref !== "auto") root.setAttribute("data-theme", pref);
  })();
  </script>
  <style>
    /* Light palette is the base; the dark palette applies when the OS prefers
       dark and the visitor has not forced light, or when the visitor forces
       dark with the theme toggle (data-theme on <html>). */
    :root {
      color-scheme: light;
      --bg: #f5f6f8;
      --card: #ffffff;
      --card-2: #f1f3f6;
      --stroke: #e3e6eb;
      --stroke-strong: #cfd4dc;
      --text: #111827;
      --muted: #4b5563;
      --faint: #5f6b7a;
      --accent: #1d4ed8;
      --accent-hover: #1e40af;
      --accent-contrast: #ffffff;
      --accent-soft: rgba(29, 78, 216, .08);
      --green: #15803d;
      --green-soft: rgba(21, 128, 61, .10);
      --amber: #92400e;
      --amber-soft: rgba(180, 83, 9, .10);
      --red: #b91c1c;
      --red-soft: rgba(185, 28, 28, .10);
      --chart-down: #15803d;
      --chart-up: #b45309;
      --grid: rgba(95, 107, 122, .22);
      --shadow: 0 1px 2px rgba(17, 24, 39, .04), 0 8px 24px -12px rgba(17, 24, 39, .10);
      --radius: 16px;
    }
    :root[data-theme="dark"] {
      color-scheme: dark;
      --bg: #0b0e13;
      --card: #12171f;
      --card-2: #1a212c;
      --stroke: #232c39;
      --stroke-strong: #34404f;
      --text: #e8ecf2;
      --muted: #aab4c3;
      --faint: #8e9aab;
      --accent: #7aa2ff;
      --accent-hover: #9ab8ff;
      --accent-contrast: #0b0e13;
      --accent-soft: rgba(122, 162, 255, .12);
      --green: #4ade80;
      --green-soft: rgba(74, 222, 128, .12);
      --amber: #fbbf24;
      --amber-soft: rgba(251, 191, 36, .12);
      --red: #f87171;
      --red-soft: rgba(248, 113, 113, .12);
      --chart-down: #4ade80;
      --chart-up: #fbbf24;
      --grid: rgba(142, 154, 171, .22);
      --shadow: 0 1px 2px rgba(0, 0, 0, .3), 0 12px 32px -16px rgba(0, 0, 0, .6);
    }
    @media (prefers-color-scheme: dark) {
      :root:not([data-theme="light"]) {
        color-scheme: dark;
        --bg: #0b0e13;
        --card: #12171f;
        --card-2: #1a212c;
        --stroke: #232c39;
        --stroke-strong: #34404f;
        --text: #e8ecf2;
        --muted: #aab4c3;
        --faint: #8e9aab;
        --accent: #7aa2ff;
        --accent-hover: #9ab8ff;
        --accent-contrast: #0b0e13;
        --accent-soft: rgba(122, 162, 255, .12);
        --green: #4ade80;
        --green-soft: rgba(74, 222, 128, .12);
        --amber: #fbbf24;
        --amber-soft: rgba(251, 191, 36, .12);
        --red: #f87171;
        --red-soft: rgba(248, 113, 113, .12);
        --chart-down: #4ade80;
        --chart-up: #fbbf24;
        --grid: rgba(142, 154, 171, .22);
        --shadow: 0 1px 2px rgba(0, 0, 0, .3), 0 12px 32px -16px rgba(0, 0, 0, .6);
      }
    }

    * { box-sizing: border-box; margin: 0; padding: 0; -webkit-tap-highlight-color: transparent; }
    html { -webkit-text-size-adjust: 100%; text-size-adjust: 100%; width: 100%; }
    body {
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", sans-serif;
      background: var(--bg);
      color: var(--text);
      min-height: 100vh;
      line-height: 1.55;
      width: 100%;
      overflow-x: hidden;
      padding: max(20px, env(safe-area-inset-top, 0px)) max(16px, env(safe-area-inset-right, 0px)) max(32px, env(safe-area-inset-bottom, 0px)) max(16px, env(safe-area-inset-left, 0px));
      word-wrap: break-word;
      overflow-wrap: break-word;
      -webkit-font-smoothing: antialiased;
    }
    button, select, a { -webkit-tap-highlight-color: transparent; }
    :focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
    .wrap {
      width: 100%;
      max-width: 1080px;
      min-width: 0;
      margin: 0 auto;
      display: flex;
      flex-direction: column;
      gap: 16px;
    }

    /* ===== top bar ===== */
    .topbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      padding: 4px 2px 6px;
    }
    .brand { display: flex; align-items: center; gap: 12px; min-width: 0; }
    .brand .mark {
      width: 42px; height: 42px; border-radius: 12px; flex-shrink: 0;
      background: var(--text); color: var(--bg);
      display: flex; align-items: center; justify-content: center;
    }
    .brand .mark svg { width: 21px; height: 21px; }
    .brand .txt { min-width: 0; }
    .brand h1 { font-size: 1.2rem; font-weight: 700; letter-spacing: -.01em; line-height: 1.25; }
    .brand .user { font-size: .82rem; color: var(--muted); margin-top: 1px; }
    .tools { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
    .seg {
      display: inline-flex; padding: 3px; gap: 2px;
      background: var(--card); border: 1px solid var(--stroke); border-radius: 10px;
    }
    .lang-btn {
      font-family: inherit; font-size: .76rem; font-weight: 600; min-width: 38px; min-height: 32px; padding: 4px 10px; border-radius: 7px;
      border: none; background: transparent; color: var(--muted); cursor: pointer;
      -webkit-appearance: none; appearance: none;
    }
    .lang-btn.active { background: var(--card-2); color: var(--text); }
    .icon-btn {
      width: 40px; height: 40px; border-radius: 10px;
      border: 1px solid var(--stroke); background: var(--card); color: var(--muted);
      display: inline-flex; align-items: center; justify-content: center;
      cursor: pointer; -webkit-appearance: none; appearance: none;
    }
    .icon-btn:hover { color: var(--text); border-color: var(--stroke-strong); }
    .icon-btn svg { width: 18px; height: 18px; }
    .icon-btn .i-sun, .icon-btn .i-moon { display: none; }
    :root[data-theme-pref="light"] .icon-btn .i-auto { display: none; }
    :root[data-theme-pref="light"] .icon-btn .i-sun { display: block; }
    :root[data-theme-pref="dark"] .icon-btn .i-auto { display: none; }
    :root[data-theme-pref="dark"] .icon-btn .i-moon { display: block; }
    .hist-grid { stroke: var(--grid); stroke-dasharray: 3 3; }
    .hist-down { stroke: var(--chart-down); }
    .hist-up { stroke: var(--chart-up); }

    /* ===== layout ===== */
    .layout { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; align-items: start; }
    .col { display: flex; flex-direction: column; gap: 16px; min-width: 0; }
    @media (min-width: 900px) {
      .layout { grid-template-columns: 360px minmax(0, 1fr); gap: 20px; }
      .col { gap: 20px; }
      .wrap { gap: 20px; }
      .col-side { position: sticky; top: 20px; }
      body { padding-top: max(32px, env(safe-area-inset-top, 0px)); }
      .brand h1 { font-size: 1.35rem; }
    }

    .card {
      background: var(--card);
      border: 1px solid var(--stroke);
      border-radius: var(--radius);
      box-shadow: var(--shadow);
    }

    /* ===== notices ===== */
    .notice { padding: 16px 18px 10px; text-align: left; }
    .notice-hd { display: flex; align-items: center; gap: 10px; }
    .notice-hd .ic {
      width: 28px; height: 28px; border-radius: 8px;
      background: var(--accent-soft); color: var(--accent);
      display: flex; align-items: center; justify-content: center; flex-shrink: 0;
    }
    .notice-hd .ic svg { width: 15px; height: 15px; }
    .notice-hd .t { flex: 1; font-size: .92rem; font-weight: 650; }
    .notice-hd .n { font-size: .74rem; font-weight: 600; color: var(--muted); background: var(--card-2); padding: 2px 9px; border-radius: 999px; }
    .notice-item { display: flex; gap: 12px; padding: 11px 0 9px; margin-top: 6px; border-top: 1px solid var(--stroke); cursor: pointer; }
    .notice-item .date { font-size: .74rem; font-weight: 600; color: var(--faint); font-variant-numeric: tabular-nums; padding-top: 2px; flex-shrink: 0; min-width: 44px; overflow-wrap: anywhere; }
    .notice-item .body { flex: 1; min-width: 0; }
    .notice-item .ttl { font-size: .88rem; font-weight: 600; display: flex; flex-wrap: wrap; align-items: center; gap: 7px; }
    .notice-item .ttl .pin { font-size: .64rem; color: var(--accent); background: var(--accent-soft); padding: 1px 6px; border-radius: 5px; font-weight: 700; }
    .notice-item .desc { font-size: .82rem; color: var(--muted); margin-top: 4px; display: none; white-space: pre-line; }
    .notice-item.open .desc { display: block; }
    .notice-item .chev { align-self: center; color: var(--faint); font-size: .66rem; transition: transform .25s; flex-shrink: 0; }
    .notice-item.open .chev { transform: rotate(180deg); }

    /* ===== QR ===== */
    .qr-card { padding: 26px 20px 22px; text-align: center; }
    .qr-card .frame {
      width: 216px; max-width: 100%; aspect-ratio: 1 / 1; margin: 0 auto; background: #fff;
      border-radius: 14px; padding: 12px; border: 1px solid var(--stroke);
    }
    .qr-card .frame img { width: 100%; height: 100%; display: block; image-rendering: pixelated; }
    .qr-card .cap { margin-top: 16px; font-size: .95rem; font-weight: 650; }
    .qr-card .cap small { display: block; font-size: .76rem; color: var(--faint); font-weight: 500; margin-top: 3px; }

    /* ===== import ===== */
    .imports { display: flex; flex-direction: column; gap: 10px; }
    .import-btn {
      display: flex; align-items: center; gap: 14px; width: 100%;
      background: var(--card); color: var(--text);
      border: 1px solid var(--stroke);
      border-radius: 14px;
      padding: 14px 16px;
      min-height: 64px;
      cursor: pointer; font-family: inherit; font-size: .95rem; font-weight: 650;
      text-align: left; text-decoration: none;
      box-shadow: var(--shadow);
      transition: border-color .15s, transform .12s ease;
      -webkit-appearance: none; appearance: none;
    }
    .import-btn:hover { border-color: var(--stroke-strong); }
    .import-btn:active { transform: scale(.985); }
    .import-btn.primary { background: var(--accent); border-color: var(--accent); color: var(--accent-contrast); }
    .import-btn.primary:hover { background: var(--accent-hover); border-color: var(--accent-hover); }
    .import-btn .ic {
      width: 40px; height: 40px; border-radius: 11px; flex-shrink: 0;
      background: var(--accent-soft); color: var(--accent);
      display: flex; align-items: center; justify-content: center;
    }
    .import-btn.primary .ic { background: rgba(255, 255, 255, .16); color: inherit; }
    :root[data-theme="dark"] .import-btn.primary .ic { background: rgba(11, 14, 19, .14); }
    @media (prefers-color-scheme: dark) {
      :root:not([data-theme="light"]) .import-btn.primary .ic { background: rgba(11, 14, 19, .14); }
    }
    .import-btn .ic svg { width: 20px; height: 20px; }
    .import-btn .tx { flex: 1; min-width: 0; overflow-wrap: anywhere; }
    .import-btn .tx small { display: block; font-size: .74rem; font-weight: 500; opacity: .82; margin-top: 1px; }
    .import-btn .go { font-size: 1.3rem; opacity: .6; line-height: 1; }

    .mini-row { display: flex; gap: 10px; }
    .mini-btn {
      flex: 1; min-width: 0;
      display: flex; align-items: center; justify-content: center; gap: 8px;
      background: var(--card);
      border: 1px solid var(--stroke);
      color: var(--text);
      border-radius: 12px;
      padding: 12px 12px;
      min-height: 46px;
      font-family: inherit; font-size: .84rem; font-weight: 600;
      cursor: pointer; text-decoration: none; text-align: center;
      transition: background .15s, border-color .15s;
      -webkit-appearance: none; appearance: none;
    }
    .mini-btn:hover { border-color: var(--stroke-strong); background: var(--card-2); }
    .mini-btn:active { transform: scale(.985); }
    .mini-btn svg { width: 16px; height: 16px; color: var(--muted); flex-shrink: 0; }
    .mini-btn.wide { flex: 2; }

    /* ===== account / history ===== */
    details summary { list-style: none; cursor: pointer; }
    details summary::-webkit-details-marker { display: none; }
    .acct { overflow: hidden; text-align: left; }
    .acct > summary { padding: 16px 20px; display: flex; align-items: center; gap: 10px; min-height: 54px; }
    .acct > summary > svg { color: var(--muted); flex-shrink: 0; }
    .acct > summary .ttl { flex: 1; font-size: .95rem; font-weight: 650; }
    .acct > summary .chev { color: var(--faint); transition: transform .25s; font-size: .7rem; }
    .acct[open] > summary .chev { transform: rotate(180deg); }
    .acct .body { padding: 0 20px 18px; }
    .bar-lab { display: flex; justify-content: space-between; gap: 10px; font-size: .78rem; color: var(--muted); margin-bottom: 7px; font-variant-numeric: tabular-nums; }
    .bar { height: 6px; background: var(--card-2); border-radius: 999px; overflow: hidden; margin-bottom: 8px; }
    .bar-fill {
      height: 100%; background: var(--accent); border-radius: 999px;
      transition: width .9s cubic-bezier(.22, 1, .36, 1);
    }
    .kv { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 11px 0; border-bottom: 1px solid var(--stroke); font-size: .88rem; }
    .kv:last-child { border-bottom: none; }
    .kv .k { color: var(--muted); flex-shrink: 0; }
    .kv .v { font-weight: 600; font-variant-numeric: tabular-nums; text-align: right; min-width: 0; overflow-wrap: anywhere; }
    .chip-row { display: flex; flex-wrap: wrap; gap: 7px; margin-top: 12px; }
    .chip { font-size: .74rem; font-weight: 650; padding: 3px 10px; border-radius: 999px; background: var(--accent-soft); color: var(--accent); }
    .chip:empty { display: none; }
    .chip.g { background: var(--green-soft); color: var(--green); }
    .chip.warn { background: var(--amber-soft); color: var(--amber); }
    .chip.bad { background: var(--red-soft); color: var(--red); }

    .hist-controls { display: flex; justify-content: space-between; align-items: center; gap: 8px; margin-bottom: 10px; flex-wrap: wrap; }
    .hist-ranges { display: inline-flex; gap: 2px; padding: 3px; background: var(--card-2); border-radius: 9px; }
    .hist-range {
      font-family: inherit; font-size: .76rem; font-weight: 600; min-height: 30px; padding: 3px 11px; border-radius: 7px;
      border: none; background: transparent; color: var(--muted);
      cursor: pointer; -webkit-appearance: none; appearance: none;
    }
    .hist-range.active { background: var(--card); color: var(--text); box-shadow: 0 1px 2px rgba(0, 0, 0, .08); }
    .hist-interval {
      font-family: inherit; font-size: .76rem; font-weight: 600; min-height: 34px; padding: 4px 26px 4px 10px; border-radius: 9px;
      border: 1px solid var(--stroke); background: var(--card); color: var(--text);
      -webkit-appearance: none; appearance: none; cursor: pointer;
      background-image: linear-gradient(45deg, transparent 50%, currentColor 50%), linear-gradient(135deg, currentColor 50%, transparent 50%);
      background-position: calc(100% - 14px) 50%, calc(100% - 10px) 50%;
      background-size: 4px 4px, 4px 4px;
      background-repeat: no-repeat;
    }
    .hist-total { display: flex; justify-content: space-between; gap: 14px; font-size: .78rem; color: var(--muted); margin-bottom: 6px; }
    .hist-total b { color: var(--text); font-variant-numeric: tabular-nums; font-weight: 650; }
    .hist-chart { width: 100%; height: 140px; display: block; }
    @media (min-width: 900px) { .hist-chart { height: 180px; } }
    .hist-empty { font-size: .8rem; color: var(--faint); padding: 28px 0; text-align: center; }

    /* ===== nodes ===== */
    .nodes { padding: 6px 20px 8px; text-align: left; }
    .nodes .hd { display: flex; align-items: center; gap: 10px; padding: 12px 0 10px; border-bottom: 1px solid var(--stroke); }
    .nodes .hd .t { font-size: .95rem; font-weight: 650; }
    .nodes .hd .n { flex: 1; font-size: .76rem; color: var(--faint); font-weight: 500; text-align: right; }
    .nodes .hd button { font-family: inherit; font-size: .78rem; font-weight: 600; color: var(--accent); background: none; border: none; cursor: pointer; min-height: 34px; padding: 4px 10px; border-radius: 8px; }
    .nodes .hd button:hover { background: var(--accent-soft); }
    .n-row { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 12px 0; border-bottom: 1px solid var(--stroke); cursor: pointer; }
    .n-row:last-child { border-bottom: none; }
    .n-row .nm { flex: 1; min-width: 0; font-size: .9rem; font-weight: 600; overflow-wrap: anywhere; }
    .n-row .nm small { display: block; font-size: .74rem; color: var(--faint); font-weight: 500; }
    .n-row .cp {
      width: 38px; height: 38px; border-radius: 10px;
      border: 1px solid var(--stroke); background: var(--card); color: var(--muted);
      display: flex; align-items: center; justify-content: center;
      cursor: pointer; flex-shrink: 0; -webkit-appearance: none; appearance: none;
    }
    .n-row .cp:hover { color: var(--text); border-color: var(--stroke-strong); background: var(--card-2); }
    .n-row .cp:active { transform: scale(.94); }
    .n-row .cp svg { width: 15px; height: 15px; }
    .n-row .raw { display: none; width: 100%; margin-top: 2px; padding: 10px 12px; border-radius: 9px; background: var(--card-2); font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: .72rem; color: var(--muted); word-break: break-all; -webkit-user-select: text; user-select: text; }
    .n-row.open .raw, .n-row.open .yaml { display: block; }
    .n-row .yaml { display: none; width: 100%; margin-top: 2px; padding: 10px 12px; border-radius: 9px; background: var(--card-2); font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: .72rem; color: var(--muted); white-space: pre-wrap; word-break: break-all; -webkit-user-select: text; user-select: text; }
    .n-row .yaml-note { margin-bottom: 8px; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Noto Sans SC", sans-serif; white-space: normal; word-break: normal; }
    .proto {
      font-size: .66rem; font-weight: 700; letter-spacing: .02em; padding: 3px 8px; border-radius: 6px; flex-shrink: 0;
      min-width: 58px; text-align: center;
      background: var(--card-2); color: var(--muted); border: 1px solid var(--stroke);
    }
    .proto.vless { color: #0369a1; }
    .proto.vmess { color: #6d28d9; }
    .proto.trojan { color: #b91c1c; }
    .proto.hy2 { color: #c2410c; }
    .proto.ss { color: #0f766e; }
    .proto.tuic { color: #a21caf; }
    .proto.wg { color: #475569; }
    .proto.anytls { color: #047857; }
    :root[data-theme="dark"] .proto.vless { color: #7dd3fc; }
    :root[data-theme="dark"] .proto.vmess { color: #c4b5fd; }
    :root[data-theme="dark"] .proto.trojan { color: #fca5a5; }
    :root[data-theme="dark"] .proto.hy2 { color: #fdba74; }
    :root[data-theme="dark"] .proto.ss { color: #5eead4; }
    :root[data-theme="dark"] .proto.tuic { color: #f0abfc; }
    :root[data-theme="dark"] .proto.wg { color: #cbd5e1; }
    :root[data-theme="dark"] .proto.anytls { color: #6ee7b7; }
    @media (prefers-color-scheme: dark) {
      :root:not([data-theme="light"]) .proto.vless { color: #7dd3fc; }
      :root:not([data-theme="light"]) .proto.vmess { color: #c4b5fd; }
      :root:not([data-theme="light"]) .proto.trojan { color: #fca5a5; }
      :root:not([data-theme="light"]) .proto.hy2 { color: #fdba74; }
      :root:not([data-theme="light"]) .proto.ss { color: #5eead4; }
      :root:not([data-theme="light"]) .proto.tuic { color: #f0abfc; }
      :root:not([data-theme="light"]) .proto.wg { color: #cbd5e1; }
      :root:not([data-theme="light"]) .proto.anytls { color: #6ee7b7; }
    }

    footer { text-align: center; color: var(--faint); font-size: .74rem; padding: 6px 0 0; letter-spacing: .02em; }

    .toast {
      position: fixed; left: 50%; bottom: max(32px, env(safe-area-inset-bottom, 0px));
      transform: translateX(-50%) translateY(12px);
      background: var(--text); color: var(--bg); padding: 10px 18px; border-radius: 12px;
      font-size: .84rem; font-weight: 600; opacity: 0; pointer-events: none;
      transition: all .25s cubic-bezier(.16, 1, .3, 1);
      z-index: 99;
      box-shadow: 0 10px 30px rgba(0, 0, 0, .18);
      max-width: 86vw;
      text-align: center;
    }
    .toast.show { opacity: 1; transform: translateX(-50%) translateY(0); }

    @media (max-width: 420px) {
      .import-btn .go { display: none; }
      .import-btn { gap: 12px; padding: 13px 14px; }
      .mini-row { flex-wrap: wrap; }
      .mini-btn.wide { flex: 1 1 100%; }
      .brand h1 { font-size: 1.08rem; }
      .acct > summary, .nodes { padding-left: 16px; padding-right: 16px; }
      .acct .body { padding-left: 16px; padding-right: 16px; }
    }
    @media (prefers-reduced-motion: reduce) {
      * { transition: none !important; }
    }
  </style>
</head>
<body>
<div class="wrap">

  <header class="topbar">
    <div class="brand">
      <div class="mark">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2 4.5 13H11l-1 9 8.5-11H12l1-9z"/></svg>
      </div>
      <div class="txt">
        <h1>{{.PageTitle}}</h1>
        <div class="user">{{.Username}}</div>
      </div>
    </div>
    <div class="tools">
      <div class="seg lang-switch">
        <button type="button" class="lang-btn" data-lang="zh" id="lang-zh">中文</button>
        <button type="button" class="lang-btn" data-lang="en" id="lang-en">EN</button>
      </div>
      <button type="button" class="icon-btn" id="themeToggle" aria-label="Theme" title="Theme">
        <svg class="i-sun" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/></svg>
        <svg class="i-moon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg>
        <svg class="i-auto" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor" stroke="none"/></svg>
      </button>
    </div>
  </header>


  {{if .Notices}}
  <section class="notice card">
    <div class="notice-hd">
      <span class="ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 11v2a1 1 0 0 0 1 1h3l4 4V6L7 10H4a1 1 0 0 0-1 1z"/><path d="M15 8.5a4 4 0 0 1 0 7"/><path d="M18 5.5a8 8 0 0 1 0 13"/></svg></span>
      <span class="t" data-i18n="notice">公告</span>
      <span class="n" data-i18n="noticeCount" data-n="{{len .Notices}}">{{len .Notices}} 条</span>
    </div>
    {{range .Notices}}
    <div class="notice-item{{if .Pinned}} open{{end}}">
      {{if .Date}}<span class="date">{{.Date}}</span>{{end}}
      <div class="body">
        <div class="ttl">{{.Title}}{{if .Pinned}}<span class="pin" data-i18n="pinned">置顶</span>{{end}}</div>
        {{if .Desc}}<div class="desc">{{.Desc}}</div>{{end}}
      </div>
      <span class="chev">&#9660;</span>
    </div>
    {{end}}
  </section>
  {{end}}


  <div class="layout">
  <div class="col col-side">
  {{if .SubQRDataURI}}
  <section class="qr-card card">
    <div class="frame"><img src="{{.SubQRDataURI}}" width="208" height="208" alt="Subscription QR"></div>
    <div class="cap">
      <span data-i18n="scanImport">扫码导入订阅</span>
      <small><span data-i18n="scanSupport">支持 Mihomo / Clash / sing-box</span>{{if .HasShadowrocketLinks}} / Shadowrocket{{end}}</small>
    </div>
  </section>
  {{end}}

  <div class="imports">
  <a class="import-btn primary" href="{{.ClashDeepLink}}" data-deeplink="Clash / Mihomo">
    <span class="ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M13 2 4.5 13H11l-1 9 8.5-11H12l1-9z"/></svg></span>
    <span class="tx">
      <span data-i18n="importClash">一键导入 Clash / Mihomo</span>
      <small><span data-i18n="importClashSub">点击自动唤起客户端</span></small>
    </span>
    <span class="go">&#8250;</span>
  </a>

  {{if .HasShadowrocketLinks}}
  <a class="import-btn" href="{{.ShadowrocketDeepLink}}" data-deeplink="Shadowrocket">
    <span class="ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M13 2 4.5 13H11l-1 9 8.5-11H12l1-9z"/></svg></span>
    <span class="tx">
      <span data-i18n="importShadowrocket">一键导入 Shadowrocket（小火箭）</span>
      <small><span data-i18n="importShadowrocketSub">YAML 订阅 · 自动唤起小火箭</span></small>
    </span>
    <span class="go">&#8250;</span>
  </a>

  <div class="mini-row" style="margin-top:8px">
    <button type="button" class="mini-btn wide" id="copyShadowrocket" data-link="{{.SubShadowrocketURL}}">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>
      <span data-i18n="copyShadowrocket">复制 Shadowrocket 订阅链接</span>
    </button>
  </div>
  {{end}}
  </div>

  <div class="mini-row">
    <button type="button" class="mini-btn wide" id="copyV2ray" data-link="{{.SubV2RayURL}}">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>
      <span data-i18n="copyV2ray">复制 V2Ray / Base64 链接</span>
    </button>
    <button type="button" class="mini-btn" id="copySub" data-link="{{.SubURL}}">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg>
      <span data-i18n="copySub">复制链接</span>
    </button>
  </div>
  </div>

  <div class="col col-main">

  <details class="acct card" open>
    <summary>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M3 3v18h18"/><path d="m7 14 4-4 4 3 5-6"/></svg>
      <span class="ttl" data-i18n="account">账号资源</span>
      <span class="chev">&#9660;</span>
    </summary>
    <div class="body">
      <div class="bar-lab">
        <span><span data-i18n="trafficUsed">已用流量</span> {{.TrafficUsedH}}</span>
        <span>{{printf "%.1f" .TrafficPct}}%</span>
      </div>
      <div class="bar"><div class="bar-fill" id="barFill" data-pct="{{printf "%.2f" .TrafficPct}}" style="width: {{printf "%.2f" .TrafficPct}}%;"></div></div>
      <div class="kv"><span class="k" data-i18n="remain">剩余流量</span><span class="v">{{if .IsUnlimited}}<span data-i18n="unlimited">不限量</span>{{else}}{{.RemainBytesH}}{{end}}</span></div>
      <div class="kv"><span class="k" data-i18n="expire">到期时间</span><span class="v">{{if .ExpireTime}}{{.ExpireTime}}{{else}}<span data-i18n="never">永久有效</span>{{end}}</span></div>
      <div class="kv"><span class="k" data-i18n="updown">上传 / 下载</span><span class="v">{{.UploadBytesH}} / {{.DownloadBytesH}}</span></div>
      <div class="kv"><span class="k" data-i18n="ipLimit">同时在线 IP 限制</span><span class="v">{{if gt .IPLimit 0}}{{.IPLimit}}{{else}}<span data-i18n="unlimited">不限量</span>{{end}}</span></div>
      {{if .HasExpiry}}
      <div class="chip-row">
        <span class="chip{{if .IsExpired}} bad{{else if le .DaysLeft 30}} warn{{else}} g{{end}}" id="daysChip" data-days="{{.DaysLeft}}" data-expired="{{if .IsExpired}}1{{else}}0{{end}}"></span>
      </div>
      {{end}}
    </div>
  </details>

  <details class="acct card" id="histCard" open data-url="{{.HistoryURL}}">
    <summary>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M3 17l6-6 4 4 8-8"/><path d="M14 7h7v7"/></svg>
      <span class="ttl" data-i18n="history">流量趋势</span>
      <span class="chev">&#9660;</span>
    </summary>
    <div class="body">
      <div class="hist-controls">
        <div class="hist-ranges" id="histRanges">
          <button type="button" class="hist-range" data-range="1h">1h</button>
          <button type="button" class="hist-range active" data-range="24h">24h</button>
          <button type="button" class="hist-range" data-range="7d">7d</button>
          <button type="button" class="hist-range" data-range="30d">30d</button>
        </div>
        <select class="hist-interval" id="histInterval" aria-label="interval"></select>
      </div>
      <div class="hist-total" id="histTotal"></div>
      <div id="histChartWrap"><div class="hist-empty" data-i18n="histLoading">加载中…</div></div>
    </div>
  </details>

  {{if .URIItems}}
  <section class="nodes card">
    <div class="hd">
      <span class="t" data-i18n="nodes">节点</span>
      <span class="n" data-i18n="nodeHint" data-n="{{.NodeCount}}">{{.NodeCount}} 个 · 点击展开</span>
      <button type="button" id="copyAll" data-i18n="copyAll">全部复制</button>
    </div>
    {{range .URIItems}}
    <div class="n-row">
      <span class="proto {{.ProtocolKey}}">{{.Protocol}}</span>
      <span class="nm">{{if .Name}}{{.Name}}{{else}}节点 {{.Index}}{{end}}{{if or .Meta .NoShareLink}}<small>{{.Meta}}{{if and .Meta .NoShareLink}} · {{end}}{{if .NoShareLink}}<span data-i18n="noShareLink">YAML 配置</span>{{end}}</small>{{end}}</span>
      {{if .NoShareLink}}
      {{if .YAML}}<button type="button" class="cp" data-yaml="1" data-link="{{.YAML}}" title="复制 YAML 配置" aria-label="复制 YAML 配置"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button>{{end}}
      <div class="yaml">{{if .YAML}}<div class="yaml-note" data-i18n="yamlNote">此页面不提供该节点的分享链接。请导入 Clash / Mihomo 订阅，或使用以下 YAML 配置。</div>{{.YAML}}{{else}}<div class="yaml-note" data-i18n="yamlUnavailable">此页面不提供该节点的分享链接。请导入 Clash / Mihomo 订阅。</div>{{end}}</div>
      {{else}}
      <button type="button" class="cp" data-link="{{.URI}}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button>
      <div class="raw">{{.URI}}</div>
      {{end}}
    </div>
    {{end}}
  </section>
  {{end}}

  </div>
  </div>

  <footer>Powered by 3m-ui</footer>
</div>
<div class="toast" id="toast"></div>
<script>
(function () {
  var I18N = {
    zh: {
      account: "账号资源",
      history: "流量趋势",
      histUp: "上传",
      histDown: "下载",
      histEmpty: "暂无流量记录",
      histLoading: "加载中…",
      auto: "自动",
      trafficUsed: "已用流量",
      remain: "剩余流量",
      unlimited: "不限量",
      expire: "到期时间",
      never: "永久有效",
      updown: "上传 / 下载",
      ipLimit: "同时在线 IP 限制",
      daysLeft: "剩余 {n} 天",
      expired: "已到期",
      notice: "公告",
      noticeCount: "{n} 条",
      pinned: "置顶",
      scanImport: "扫码导入订阅",
      scanSupport: "支持 Mihomo / Clash / sing-box",
      importClash: "一键导入 Clash / Mihomo",
      importClashSub: "点击自动唤起客户端",
      importShadowrocket: "一键导入 Shadowrocket（小火箭）",
      importShadowrocketSub: "YAML 订阅 · 自动唤起小火箭",
      copySub: "复制链接",
      copyV2ray: "复制 V2Ray / Base64 链接",
      copyShadowrocket: "复制 Shadowrocket 订阅链接",
      shadowrocketCopied: "Shadowrocket 订阅链接已复制",
      nodes: "节点",
      nodeHint: "{n} 个 · 点击展开",
      copyAll: "全部复制",
      copied: "已复制到剪贴板",
      copyFail: "复制失败，请手动复制",
      subCopied: "订阅链接已复制",
      v2rayCopied: "V2Ray / Base64 链接已复制",
      allCopied: "已复制全部 {n} 个节点",
      nodeCopied: "节点链接已复制",
      noShareLink: "YAML 配置",
      yamlNote: "此页面不提供该节点的分享链接。请导入 Clash / Mihomo 订阅，或使用以下 YAML 配置。",
      yamlUnavailable: "此页面不提供该节点的分享链接。请导入 Clash / Mihomo 订阅。",
      copyYAML: "复制 YAML 配置",
      yamlCopied: "节点 YAML 配置已复制",
      noLinksToCopy: "没有可复制的节点链接，请导入 Clash / Mihomo 订阅",
      allCopiedPartial: "已复制 {n} 个节点链接；另有 {m} 个节点仅提供 YAML，未包含在内",
      importing: "正在唤起 {app}；未响应请点「复制链接」手动导入",
      themeAuto: "主题：跟随系统",
      themeLight: "主题：浅色",
      themeDark: "主题：深色"
    },
    en: {
      account: "Account",
      history: "Traffic history",
      histUp: "Uploaded",
      histDown: "Downloaded",
      histEmpty: "No traffic history yet",
      histLoading: "Loading…",
      auto: "Auto",
      trafficUsed: "Traffic used",
      remain: "Remaining",
      unlimited: "Unlimited",
      expire: "Expire",
      never: "Never",
      updown: "Upload / Download",
      ipLimit: "IP limit",
      daysLeft: "{n} days left",
      expired: "Expired",
      notice: "Announcements",
      noticeCount: "{n}",
      pinned: "Pinned",
      scanImport: "Scan to import",
      scanSupport: "Mihomo / Clash / sing-box",
      importClash: "One-tap import Clash / Mihomo",
      importClashSub: "Opens your client automatically",
      importShadowrocket: "One-tap import Shadowrocket",
      importShadowrocketSub: "YAML subscription · opens Shadowrocket",
      copySub: "Copy link",
      copyV2ray: "Copy V2Ray / Base64 link",
      copyShadowrocket: "Copy Shadowrocket subscription link",
      shadowrocketCopied: "Shadowrocket subscription link copied",
      nodes: "Nodes",
      nodeHint: "{n} nodes · tap to expand",
      copyAll: "Copy all",
      copied: "Copied to clipboard",
      copyFail: "Copy failed — please copy manually",
      subCopied: "Subscription link copied",
      v2rayCopied: "V2Ray / Base64 link copied",
      allCopied: "Copied all {n} nodes",
      nodeCopied: "Node link copied",
      noShareLink: "YAML configuration",
      yamlNote: "This page does not provide a share link for this node. Import the Clash / Mihomo subscription or use the YAML configuration below.",
      yamlUnavailable: "This page does not provide a share link for this node. Import the Clash / Mihomo subscription.",
      copyYAML: "Copy YAML configuration",
      yamlCopied: "Node YAML configuration copied",
      noLinksToCopy: "No node links to copy. Import the Clash / Mihomo subscription.",
      allCopiedPartial: "Copied {n} node links; {m} YAML-only nodes were not included",
      importing: "Launching {app} — if nothing happens, copy the link manually",
      themeAuto: "Theme: follow system",
      themeLight: "Theme: light",
      themeDark: "Theme: dark"
    }
  };

  function detectLang() {
    try {
      var q = new URLSearchParams(location.search).get("lang");
      if (q === "zh" || q === "en") return q;
    } catch (e) {}
    try {
      var saved = localStorage.getItem("3m-ui-sub-lang");
      if (saved === "zh" || saved === "en") return saved;
    } catch (e) {}
    var nav = (navigator.language || navigator.userLanguage || "en").toLowerCase();
    return nav.indexOf("zh") === 0 ? "zh" : "en";
  }

  var lang = detectLang();
  var toast = document.getElementById("toast"), toastTimer;

  function showToast(text) {
    toast.textContent = text;
    toast.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { toast.classList.remove("show"); }, 2400);
  }

  function fillPlaceholders(el, text) {
    return text
      .split("{n}").join(el.getAttribute("data-n") || "")
      .split("{app}").join(el.getAttribute("data-app") || "");
  }

  function renderDaysChip() {
    var chip = document.getElementById("daysChip");
    if (!chip) return;
    var dict = I18N[lang];
    var expired = chip.getAttribute("data-expired") === "1";
    var days = parseInt(chip.getAttribute("data-days") || "0", 10) || 0;
    chip.textContent = expired ? dict.expired : dict.daysLeft.split("{n}").join(String(days));
  }

  function applyLang(l) {
    lang = l === "zh" ? "zh" : "en";
    try { localStorage.setItem("3m-ui-sub-lang", lang); } catch (e) {}
    var dict = I18N[lang];
    document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
    document.querySelectorAll("[data-i18n]").forEach(function (el) {
      var key = el.getAttribute("data-i18n");
      if (dict[key]) el.textContent = fillPlaceholders(el, dict[key]);
    });
    document.getElementById("lang-zh").classList.toggle("active", lang === "zh");
    document.getElementById("lang-en").classList.toggle("active", lang === "en");
    document.querySelectorAll('.n-row .cp[data-yaml]').forEach(function (b) {
      b.setAttribute("title", dict.copyYAML);
      b.setAttribute("aria-label", dict.copyYAML);
    });
    renderDaysChip();
    renderThemeLabel();
    if (window.__histReload) window.__histReload();
  }

  function fallbackCopy(text, ok, fail) {
    var ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.setAttribute("aria-hidden", "true");
    // iOS / WebView: keep in viewport, avoid display:none (breaks select).
    ta.style.position = "fixed";
    ta.style.top = "0";
    ta.style.left = "0";
    ta.style.width = "2em";
    ta.style.height = "2em";
    ta.style.padding = "0";
    ta.style.margin = "0";
    ta.style.border = "none";
    ta.style.outline = "none";
    ta.style.boxShadow = "none";
    ta.style.background = "transparent";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    try { ta.setSelectionRange(0, text.length); } catch (e) {}
    var success = false;
    try {
      success = document.execCommand("copy");
    } catch (e) {
      success = false;
    }
    document.body.removeChild(ta);
    showToast(success ? ok : fail);
  }

  function copyText(text, okMsg) {
    var ok = okMsg || I18N[lang].copied;
    var fail = I18N[lang].copyFail;
    text = (text || "").replace(/^\s+|\s+$/g, "");
    if (!text) { showToast(fail); return; }
    // Prefer async Clipboard API on secure contexts; always have a sync fallback
    // for HTTP panel access, older WebViews, and some in-app browsers.
    if (navigator.clipboard && typeof navigator.clipboard.writeText === "function" && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(function () {
        showToast(ok);
      }).catch(function () {
        fallbackCopy(text, ok, fail);
      });
      return;
    }
    fallbackCopy(text, ok, fail);
  }

  // Deep-link import buttons: show guidance; the browser handles the scheme.
  document.querySelectorAll("a[data-deeplink]").forEach(function (a) {
    a.addEventListener("click", function () {
      showToast(I18N[lang].importing.split("{app}").join(a.getAttribute("data-deeplink") || ""));
    });
  });

  // Notice items expand / collapse.
  document.querySelectorAll(".notice-item").forEach(function (n) {
    n.addEventListener("click", function () { n.classList.toggle("open"); });
  });

  // Node rows: tap to expand the raw URI; copy button copies it.
  document.querySelectorAll(".n-row").forEach(function (n) {
    n.addEventListener("click", function (e) {
      if (e.target.closest && e.target.closest(".cp")) return;
      n.classList.toggle("open");
    });
    var cp = n.querySelector(".cp");
    if (cp) {
      cp.addEventListener("click", function () {
        var msg = cp.getAttribute("data-yaml") ? I18N[lang].yamlCopied : I18N[lang].nodeCopied;
        copyText(cp.getAttribute("data-link") || "", msg);
      });
    }
  });

  document.getElementById("copySub").addEventListener("click", function () {
    copyText(this.getAttribute("data-link") || "", I18N[lang].subCopied);
  });
  document.getElementById("copyV2ray").addEventListener("click", function () {
    copyText(this.getAttribute("data-link") || "", I18N[lang].v2rayCopied);
  });
  var copyShadowrocket = document.getElementById("copyShadowrocket");
  if (copyShadowrocket) copyShadowrocket.addEventListener("click", function () {
    copyText(this.getAttribute("data-link") || "", I18N[lang].shadowrocketCopied);
  });
  var copyAll = document.getElementById("copyAll");
  if (copyAll) copyAll.addEventListener("click", function () {
    var uris = [];
    document.querySelectorAll(".n-row .raw").forEach(function (r) {
      var t = (r.textContent || "").replace(/^\s+|\s+$/g, "");
      if (t) uris.push(t);
    });
    var skipped = document.querySelectorAll(".n-row .yaml").length;
    var msg = skipped > 0
      ? I18N[lang].allCopiedPartial.split("{n}").join(String(uris.length)).split("{m}").join(String(skipped))
      : I18N[lang].allCopied.split("{n}").join(String(uris.length));
    if (uris.length === 0 && skipped > 0) {
      showToast(I18N[lang].noLinksToCopy);
      return;
    }
    copyText(uris.join("\n"), msg);
  });

  // Theme: follow the OS by default; the toggle cycles auto -> light -> dark
  // -> auto and remembers the choice. The <head> script applies a saved
  // choice before first paint.
  var themeOrder = ["auto", "light", "dark"];
  function currentThemePref() {
    var p = document.documentElement.getAttribute("data-theme-pref");
    return themeOrder.indexOf(p) >= 0 ? p : "auto";
  }
  function renderThemeLabel() {
    var btn = document.getElementById("themeToggle");
    if (!btn) return;
    var p = currentThemePref();
    var label = I18N[lang][p === "light" ? "themeLight" : p === "dark" ? "themeDark" : "themeAuto"];
    btn.setAttribute("aria-label", label);
    btn.setAttribute("title", label);
  }
  function applyThemePref(p) {
    var root = document.documentElement;
    root.setAttribute("data-theme-pref", p);
    if (p === "light" || p === "dark") root.setAttribute("data-theme", p);
    else root.removeAttribute("data-theme");
    try {
      if (p === "auto") localStorage.removeItem("3m-ui-sub-theme");
      else localStorage.setItem("3m-ui-sub-theme", p);
    } catch (e) {}
    renderThemeLabel();
  }
  var themeToggle = document.getElementById("themeToggle");
  if (themeToggle) themeToggle.addEventListener("click", function () {
    var i = themeOrder.indexOf(currentThemePref());
    applyThemePref(themeOrder[(i + 1) % themeOrder.length]);
  });

  document.getElementById("lang-zh").addEventListener("click", function () { applyLang("zh"); });
  document.getElementById("lang-en").addEventListener("click", function () { applyLang("en"); });

  // Traffic bar: server renders the final width (works without JS); JS replays
  // the fill animation from zero on capable clients.
  var bar = document.getElementById("barFill");
  if (bar) {
    var pct = parseFloat(bar.getAttribute("data-pct")) || 0;
    bar.style.width = "0%";
    requestAnimationFrame(function () {
      requestAnimationFrame(function () { bar.style.width = pct + "%"; });
    });
  }

  // Traffic history chart: uses the subscription-token-authenticated history
  // API (data-url rendered by the template). Range/interval selectors rebuild
  // the SVG timeline from the server's aggregated buckets.
  var histCard = document.getElementById("histCard");
  if (histCard) {
    var histUrl = histCard.getAttribute("data-url") || "";
    var histState = { range: "24h", interval: "auto" };
    var histIntervals = {
      "1h": ["auto", "1m", "5m"],
      "24h": ["auto", "15m", "1h", "6h"],
      "7d": ["auto", "1h", "6h", "1d"],
      "30d": ["auto", "6h", "1d"]
    };
    var histRangeEl = document.getElementById("histRanges");
    var histIntervalEl = document.getElementById("histInterval");
    var histTotalEl = document.getElementById("histTotal");
    var histWrapEl = document.getElementById("histChartWrap");

    var fmtBytes = function (n) {
      n = Number(n) || 0;
      var u = ["B", "KiB", "MiB", "GiB", "TiB"], i = 0;
      while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
      return (i === 0 ? String(Math.round(n)) : n.toFixed(2)) + " " + u[i];
    };

    var fillHistIntervals = function () {
      var opts = histIntervals[histState.range] || ["auto"];
      if (opts.indexOf(histState.interval) < 0) histState.interval = "auto";
      histIntervalEl.innerHTML = "";
      opts.forEach(function (v) {
        var o = document.createElement("option");
        o.value = v;
        o.textContent = v === "auto" ? I18N[lang].auto : v;
        histIntervalEl.appendChild(o);
      });
      histIntervalEl.value = histState.interval;
    };

    var drawHistory = function (data) {
      var pts = (data && data.points) || [];
      var maxV = 0;
      pts.forEach(function (p) { maxV = Math.max(maxV, p.upload_bytes || 0, p.download_bytes || 0); });
      histTotalEl.innerHTML = "";
      if (!data || !pts.length || maxV <= 0) {
        histWrapEl.innerHTML = '<div class="hist-empty">' + I18N[lang].histEmpty + '</div>';
        return;
      }
      var up = document.createElement("span");
      up.textContent = I18N[lang].histUp + " ";
      var upb = document.createElement("b");
      upb.textContent = fmtBytes(data.total_upload_bytes);
      up.appendChild(upb);
      var dn = document.createElement("span");
      dn.textContent = I18N[lang].histDown + " ";
      var dnb = document.createElement("b");
      dnb.textContent = fmtBytes(data.total_download_bytes);
      dn.appendChild(dnb);
      histTotalEl.appendChild(up);
      histTotalEl.appendChild(dn);

      var NS = "http://www.w3.org/2000/svg";
      var W = 340, H = 96, P = 4;
      var svg = document.createElementNS(NS, "svg");
      svg.setAttribute("viewBox", "0 0 " + W + " " + H);
      svg.setAttribute("class", "hist-chart");
      svg.setAttribute("preserveAspectRatio", "none");
      [0.25, 0.5, 0.75].forEach(function (f) {
        var ln = document.createElementNS(NS, "line");
        ln.setAttribute("x1", "0"); ln.setAttribute("x2", String(W));
        ln.setAttribute("y1", String(H * f)); ln.setAttribute("y2", String(H * f));
        ln.setAttribute("class", "hist-grid");
        ln.setAttribute("stroke-dasharray", "3 3");
        svg.appendChild(ln);
      });
      var poly = function (key, color) {
        var d = pts.map(function (p, i) {
          var x = pts.length > 1 ? (i / (pts.length - 1)) * W : W / 2;
          var y = H - P - ((p[key] || 0) / maxV) * (H - P * 2);
          return x.toFixed(1) + "," + y.toFixed(1);
        });
        var pl = document.createElementNS(NS, "polyline");
        pl.setAttribute("points", d.join(" "));
        pl.setAttribute("fill", "none");
        pl.setAttribute("class", color);
        pl.setAttribute("stroke-width", "1.8");
        pl.setAttribute("stroke-linejoin", "round");
        svg.appendChild(pl);
      };
      poly("download_bytes", "hist-down");
      poly("upload_bytes", "hist-up");
      histWrapEl.innerHTML = "";
      histWrapEl.appendChild(svg);

      var axis = document.createElement("div");
      axis.className = "hist-total";
      axis.style.marginTop = "2px";
      var p2 = function (x) { return x < 10 ? "0" + x : "" + x; };
      var longRange = histState.range === "7d" || histState.range === "30d";
      var tf = function (iso) {
        var d = new Date(iso);
        return longRange ? (p2(d.getMonth() + 1) + "-" + p2(d.getDate())) : (p2(d.getHours()) + ":" + p2(d.getMinutes()));
      };
      var left = document.createElement("span");
      left.textContent = tf(pts[0].time);
      var right = document.createElement("span");
      right.textContent = tf(pts[pts.length - 1].time);
      axis.appendChild(left);
      axis.appendChild(right);
      histWrapEl.appendChild(axis);
    };

    var loadHistory = function () {
      if (!histUrl) {
        histWrapEl.innerHTML = '<div class="hist-empty">' + I18N[lang].histEmpty + '</div>';
        return;
      }
      histWrapEl.innerHTML = '<div class="hist-empty">' + I18N[lang].histLoading + '</div>';
      var url = histUrl + "?range=" + encodeURIComponent(histState.range) + "&interval=" + encodeURIComponent(histState.interval);
      fetch(url, { credentials: "same-origin" })
        .then(function (r) { return r.ok ? r.json() : null; })
        .then(function (data) {
          if (data) drawHistory(data);
          else histWrapEl.innerHTML = '<div class="hist-empty">' + I18N[lang].histEmpty + '</div>';
        })
        .catch(function () {
          histWrapEl.innerHTML = '<div class="hist-empty">' + I18N[lang].histEmpty + '</div>';
        });
    };

    window.__histReload = function () { fillHistIntervals(); loadHistory(); };

    histRangeEl.addEventListener("click", function (e) {
      var btn = e.target.closest ? e.target.closest(".hist-range") : null;
      if (!btn) return;
      histState.range = btn.getAttribute("data-range");
      histState.interval = "auto";
      histRangeEl.querySelectorAll(".hist-range").forEach(function (b) {
        b.classList.toggle("active", b === btn);
      });
      fillHistIntervals();
      loadHistory();
    });
    histIntervalEl.addEventListener("change", function () {
      histState.interval = histIntervalEl.value;
      loadHistory();
    });
  }

  applyLang(lang);
})();
</script>
</body>
</html>
`
