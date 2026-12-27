package vpngate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testService(t *testing.T) (*Service, *httptest.Server) {
	t.Helper()
	fixture, err := os.ReadFile("testdata/vpngate_sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/iphone":
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write(fixture)
		case "/batch":
			// Deterministic test stub for IP->ISP mapping keyed by fixture order.
			var ips []string
			_ = json.NewDecoder(r.Body).Decode(&ips)
			items := make([]map[string]interface{}, 0, len(ips))
			for _, ip := range ips {
				isp := "NTT Communications"
				if strings.HasPrefix(ip, "60.") || strings.HasPrefix(ip, "222.") {
					isp = "SoftBank Corp."
				}
				items = append(items, map[string]interface{}{"status": "success", "query": ip, "isp": isp, "org": isp, "as": "AS0 test"})
			}
			_ = json.NewEncoder(w).Encode(items)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	svc := NewServiceWithClients(srv.Client(), srv.Client(), srv.URL+"/iphone", srv.URL+"/batch")
	return svc, srv
}

func TestVPNGateListFilterAndNoPrivateKeyLeak(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	res, err := svc.List(ctx, ListQuery{Country: "JP", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalMatching != 3 {
		t.Fatalf("JP count = %d, want 3", res.TotalMatching)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "PRIVATE KEY") || strings.Contains(string(raw), "IyMjIy") {
		t.Fatal("list response must not leak OpenVPN private keys or base64 blobs")
	}

	// ISP lookup via batched HTTP endpoint; SoftBank filter on IP 222.118.238.58 (KR).
	kr, err := svc.List(ctx, ListQuery{Country: "KR", ISP: "SoftBank"})
	if err != nil {
		t.Fatal(err)
	}
	if kr.TotalMatching != 1 || kr.Servers[0].ISP != "SoftBank Corp." {
		t.Fatalf("ISP filter mismatch: %+v err=%s", kr.Servers, kr.ISPLookupErr)
	}
}

func TestVPNGateOpenVPNConversionAndImport(t *testing.T) {
	svc, _ := testService(t)
	res, err := svc.List(context.Background(), ListQuery{Country: "JP"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := svc.LookupByIPs(context.Background(), []string{res.Servers[0].IP})
	if err != nil || len(entries) != 1 {
		t.Fatalf("lookup: %v", err)
	}
	proxy, err := OpenVPNToProxy(entries[0].OvpnB64, "vg-test")
	if err != nil {
		t.Fatalf("OpenVPNToProxy: %v", err)
	}
	if proxy.Type != "openvpn" || proxy.Port == nil || proxy.Options["ca"] == nil || proxy.Options["cert"] == nil || proxy.Options["key"] == nil {
		t.Fatalf("incomplete openvpn proxy: type=%s keys=%v", proxy.Type, keysOf(proxy.Options))
	}

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&models.PanelSetting{}, &models.Config{}); err != nil {
		t.Fatal(err)
	}
	out, err := Import(context.Background(), db, svc, ImportRequest{IPs: []string{res.Servers[0].IP}})
	if err != nil || out.Count != 1 {
		t.Fatalf("import 1: count=%d failed=%+v err=%v", out.Count, out.Failed, err)
	}
	// Second import of the same IP must get a fresh non-colliding name.
	out2, err := Import(context.Background(), db, svc, ImportRequest{IPs: []string{res.Servers[0].IP}})
	if err != nil || out2.Count != 1 || out2.Created[0] == out.Created[0] {
		t.Fatalf("import 2 collision handling failed: %+v err=%v", out2, err)
	}
	sr, err := config.GetServerRouting(db)
	if err != nil || len(sr.Proxies) != 2 {
		t.Fatalf("server routing proxies = %d err=%v", len(sr.Proxies), err)
	}
}

func keysOf(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
