package router_test

import (
	"encoding/base64"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo"
	mihomocfg "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/system"
	"github.com/kazeyukiro/3m-ui/backend/internal/traffic"
	"gopkg.in/yaml.v3"
)

func TestSubscriptionHTMLListsEveryDeliveredNode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("THREE_M_UI_ALLOW_PRIVATE", "1")
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Server.Mode = "debug"
	cfg.Database.Path = dir + "/db.sqlite"
	cfg.Mihomo.Binary = "/tmp/dummy-nonexistent"
	cfg.Mihomo.Config = dir + "/config.yaml"
	cfg.JWT.Secret = "test-secret-for-html-nodes"

	db, err := database.InitDB(cfg.Database.Path)
	if err != nil {
		t.Fatal(err)
	}
	security.InitCredentialKey("test-html-nodes-credential-key")
	enc, err := security.Encrypt("pass-123")
	if err != nil {
		t.Fatal(err)
	}
	create := func(v interface{}) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}

	var externalHits int32
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&externalHits, 1)
		_, _ = w.Write([]byte("proxies:\n" +
			"  - {name: external-ss, type: ss, server: ext.example.com, port: 8388, cipher: aes-256-gcm, password: ext-pass}\n" +
			"  - {name: '<b>external-trojan</b>', type: trojan, server: ext2.example.com, port: 443, password: ext-pass2, private-key: server-only-secret, tfo: true}\n"))
	}))
	defer ext.Close()

	const uuid = "66666666-6666-6666-6666-666666666666"
	pu := models.ProxyUser{Username: "pageuser", UUID: uuid, SubToken: "html-nodes-token", PasswordEncrypted: enc, Enabled: true, ExternalLinks: ext.URL}
	create(&pu)

	vlessCfg := `{"users":[{"username":"pageuser","uuid":"` + uuid + `"}]}`
	listeners := []models.Listener{
		{Name: "local-naive", Protocol: "naive", Port: "12001", Enabled: true, PublicHost: "node.example.com", Config: `{"network":["udp"],"users":{"pageuser":"pass-123"}}`},
		{Name: "local-vless", Protocol: "vless", Port: "12002", Enabled: true, PublicHost: "node.example.com", Config: vlessCfg},
		{Name: "local-disabled", Protocol: "vless", Port: "12003", Enabled: false, PublicHost: "node.example.com", Config: vlessCfg},
		{Name: "local-unbound", Protocol: "vless", Port: "12004", Enabled: true, PublicHost: "node.example.com", Config: vlessCfg},
	}
	for i := range listeners {
		create(&listeners[i])
		if listeners[i].Name != "local-unbound" {
			create(&models.ListenerUser{ListenerID: listeners[i].ID, ProxyUserID: pu.ID})
		}
	}

	remote := models.RemoteServer{Name: "remote", BaseURL: "https://remote.example.com", Enabled: true}
	create(&remote)
	disabledRemote := models.RemoteServer{Name: "remote-disabled", BaseURL: "https://disabled.example.com", Enabled: true}
	create(&disabledRemote)
	if err := db.Model(&disabledRemote).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}

	remoteURI := "trojan://remote-pass@remote.example.com:443#remote-trojan"
	uriOnly := "trojan://uri-pass@uri.example.com:443#remote-uri-only"
	mirrors := []models.RemoteNodeMirror{
		{RemoteServerID: remote.ID, RemoteNodeID: 1, Name: "remote-trojan", Enabled: true, ShareURI: remoteURI,
			ClientYAML: "proxies:\n  - {name: remote-trojan, type: trojan, server: remote.example.com, port: 443, password: remote-pass}\n"},
		{RemoteServerID: remote.ID, RemoteNodeID: 2, Name: "remote-naive", Enabled: true,
			ClientYAML: "proxies:\n  - {name: remote-naive, type: naive, server: remote.example.com, port: 8443, username: u, password: p}\n"},
		{RemoteServerID: remote.ID, RemoteNodeID: 3, Name: "remote-uri-only", Enabled: true, ShareURI: uriOnly},
		{RemoteServerID: disabledRemote.ID, RemoteNodeID: 4, Name: "remote-retracted", Enabled: true, ShareURI: "trojan://x@disabled.example.com:443#remote-retracted",
			ClientYAML: "proxies:\n  - {name: remote-retracted, type: trojan, server: disabled.example.com, port: 443, password: x}\n"},
		{RemoteServerID: remote.ID, RemoteNodeID: 5, Name: "remote-unbound", Enabled: true,
			ClientYAML: "proxies:\n  - {name: remote-unbound, type: trojan, server: remote.example.com, port: 443, password: x}\n"},
	}
	for i := range mirrors {
		create(&mirrors[i])
		if mirrors[i].Name != "remote-unbound" {
			create(&models.ProxyUserRemoteNode{ProxyUserID: pu.ID, RemoteNodeMirrorID: mirrors[i].ID})
		}
	}

	visual := mihomocfg.DefaultVisualConfig()
	visual.ClientMPTCP = true
	visual.Proxies = []mihomocfg.ProxyEntry{{Name: "visual-socks", Type: "socks5", Server: "visual.example.com", Port: 1080}}
	if err := mihomocfg.SaveVisualConfig(db, visual); err != nil {
		t.Fatal(err)
	}

	r := router.SetupRouterWithDeps(router.Deps{
		DB: db, Config: cfg, Mihomo: mihomo.NewService(cfg), System: system.NewService(), Traffic: traffic.NewService(),
	})
	get := func(q string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/client/sub/"+pu.SubToken+q, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d body %s", q, w.Code, w.Body.String())
		}
		return w.Body.String()
	}

	var clash struct {
		Proxies []map[string]interface{} `yaml:"proxies"`
	}
	if err := yaml.Unmarshal([]byte(get("?target=mihomo")), &clash); err != nil {
		t.Fatal(err)
	}
	// 2 local + 2 remote + 2 external + 1 visual.
	if len(clash.Proxies) != 7 {
		t.Fatalf("mihomo proxies = %d, want 7: %#v", len(clash.Proxies), clash.Proxies)
	}

	atomic.StoreInt32(&externalHits, 0)
	page := get("?html=1")
	if got := atomic.LoadInt32(&externalHits); got != 1 {
		t.Errorf("HTML page fetched external subscription %d times, want 1", got)
	}
	parts := strings.Split(page, "\n    <div class=\"n-row\">")[1:]
	// All Mihomo nodes plus the previously visible URI-only remote node.
	want := len(clash.Proxies) + 1
	if len(parts) != want {
		t.Fatalf("HTML node rows = %d, want %d\n%s", len(parts), want, strings.Join(regexp.MustCompile("<span class=\"nm\">[^<]*").FindAllString(page, -1), "\n"))
	}
	if !strings.Contains(page, fmt.Sprintf("data-i18n=\"nodeHint\" data-n=\"%d\"", want)) {
		t.Errorf("node count does not show %d", want)
	}
	if strings.Contains(page, "<b>external-trojan</b>") {
		t.Error("external node name was not escaped")
	}
	if strings.Contains(page, "_shadowrocket-naive-quic") {
		t.Error("internal marker leaked into HTML page")
	}
	if strings.Contains(page, "server-only-secret") {
		t.Error("server-only key leaked into HTML page")
	}
	for _, hidden := range []string{"local-disabled", "local-unbound", "remote-retracted", "remote-unbound"} {
		if strings.Contains(page, hidden) {
			t.Errorf("page shows node that is not delivered: %s", hidden)
		}
	}

	rawRe := regexp.MustCompile("(?s)<div class=\"raw\">(.*?)</div>")
	uriLinks := map[string]bool{}
	yamlTypes := map[string]string{}
	for _, part := range parts {
		body := part
		if i := strings.Index(body, "\n    </div>"); i >= 0 {
			body = body[:i]
		}
		if m := rawRe.FindStringSubmatch(body); m != nil {
			u := html.UnescapeString(m[1])
			uriLinks[u] = true
			if !strings.Contains(html.UnescapeString(body), "data-link=\""+u+"\"") {
				t.Errorf("copy button does not match displayed URI %q", u)
			}
			continue
		}
		const marker = "<div class=\"yaml\">"
		i := strings.Index(body, marker)
		if i < 0 {
			t.Errorf("row has neither URI nor YAML: %s", body)
			continue
		}
		y := body[i+len(marker):]
		if j := strings.Index(y, "</div>"); j >= 0 {
			y = y[j+len("</div>"):]
		}
		y = html.UnescapeString(strings.TrimSuffix(strings.TrimSpace(y), "</div>"))
		var one struct {
			Proxies []map[string]interface{} `yaml:"proxies"`
		}
		if err := yaml.Unmarshal([]byte(y), &one); err != nil || len(one.Proxies) != 1 {
			t.Errorf("displayed YAML is invalid: %v\n%s", err, y)
			continue
		}
		p := one.Proxies[0]
		found := false
		for _, delivered := range clash.Proxies {
			if reflect.DeepEqual(p, delivered) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("displayed YAML differs from delivered subscription: %#v", p)
		}
		yamlTypes[fmt.Sprint(p["name"])] = fmt.Sprint(p["type"])
		if !strings.Contains(body, "data-yaml=\"1\"") {
			t.Errorf("YAML node copy button is not marked as YAML: %s", body)
		}
	}

	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(get("?target=v2ray")))
	if err != nil {
		t.Fatal(err)
	}
	v2 := strings.Split(strings.TrimSpace(string(decoded)), "\n")
	if len(uriLinks) != len(v2) {
		t.Errorf("HTML share links = %d, v2ray subscription = %d", len(uriLinks), len(v2))
	}
	for _, u := range v2 {
		if !uriLinks[strings.TrimSpace(u)] {
			t.Errorf("HTML page missing share link %q", u)
		}
	}
	wantYAML := map[string]string{
		"local-naive": "naive",
		fmt.Sprintf("R%d-remote-naive", remote.ID): "naive",
		"visual-socks":           "socks5",
		"external-ss":            "ss",
		"<b>external-trojan</b>": "trojan",
	}
	if len(yamlTypes) != len(wantYAML) {
		t.Errorf("YAML-only nodes = %#v, want %#v", yamlTypes, wantYAML)
	}
	for name, typ := range wantYAML {
		if yamlTypes[name] != typ {
			t.Errorf("YAML node %q type = %q, want %q", name, yamlTypes[name], typ)
		}
	}

	// A user whose only node has no share link must still see that node.
	visual.Proxies = nil
	if err := mihomocfg.SaveVisualConfig(db, visual); err != nil {
		t.Fatal(err)
	}
	only := models.ProxyUser{Username: "onlynaive", UUID: "77777777-7777-7777-7777-777777777777", SubToken: "html-nodes-only-naive", PasswordEncrypted: enc, Enabled: true}
	create(&only)
	l := models.Listener{Name: "only-naive", Protocol: "naive", Port: "12005", Enabled: true, PublicHost: "node.example.com", Config: `{"users":{"onlynaive":"pass-123"}}`}
	create(&l)
	create(&models.ListenerUser{ListenerID: l.ID, ProxyUserID: only.ID})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/client/sub/"+only.SubToken+"?html=1", nil))
	if w.Code != http.StatusOK || strings.Count(w.Body.String(), "<div class=\"n-row\">") != 1 || !strings.Contains(w.Body.String(), "<span class=\"nm\">only-naive") {
		t.Errorf("only-Naive user page: status %d, rows %d", w.Code, strings.Count(w.Body.String(), "<div class=\"n-row\">"))
	}
}
