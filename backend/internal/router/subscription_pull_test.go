package router_test

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/database"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func TestSubscriptionChargesOnlySuccessfulResponse(t *testing.T) {
	security.InitCredentialKey("test-secret")
	db, err := database.InitDB(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := user.NewService(db)
	u, err := svc.Create(user.CreateInput{Username: "pending", StartOnFirstUse: true, ExpireDaysAfterFirst: 30, SubPullLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	g := gin.New()
	router.RegisterPublicSubscriptionRoutes(g.Group("/api/v1"), db, &config.Config{})
	get := func(target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/client/sub/"+u.SubToken+"?target="+target, nil))
		return w
	}
	checkUnused := func() {
		t.Helper()
		actual, err := svc.GetByID(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		if actual.SubPullCount != 0 || actual.FirstConnectedAt != nil || actual.SubPullWindowStart != nil || !actual.ExpireTime.IsZero() {
			t.Fatal("failed response consumed quota or started expiry")
		}
	}
	if r := get("clash"); r.Code != 422 {
		t.Fatalf("no listeners: got status %d", r.Code)
	}
	checkUnused()
	l := models.Listener{Name: "test", Protocol: "vless", Port: "10086", PublicHost: "edge.example", Enabled: true, Config: "{}"}
	if err := db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ListenerUser{ListenerID: l.ID, ProxyUserID: u.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if r := get("unsupported"); r.Code != 400 {
		t.Fatalf("bad target: got status %d", r.Code)
	}
	checkUnused()

	// Force an error after the counter update. Both writes must roll back.
	if err := db.Exec("CREATE TRIGGER first_use_fail BEFORE UPDATE OF first_connected_at ON proxy_users BEGIN SELECT RAISE(ABORT, 'first use failed'); END").Error; err != nil {
		t.Fatal(err)
	}
	if r := get("clash"); r.Code != 500 {
		t.Fatalf("failed first use: got status %d", r.Code)
	}
	checkUnused()
	if err := db.Exec("DROP TRIGGER first_use_fail").Error; err != nil {
		t.Fatal(err)
	}

	const pulls = 6
	responses := make(chan *httptest.ResponseRecorder, pulls)
	for i := 0; i < pulls; i++ {
		go func() { responses <- get("clash") }()
	}
	var accepted int
	var header string
	for i := 0; i < pulls; i++ {
		r := <-responses
		switch r.Code {
		case 200:
			accepted++
			header = r.Header().Get("Subscription-Userinfo")
		case 429:
		default:
			t.Errorf("unexpected status %d", r.Code)
		}
	}
	got, err := svc.GetByID(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if accepted != 1 || got.SubPullCount != 1 || got.FirstConnectedAt == nil || got.ExpireTime.IsZero() ||
		!strings.Contains(header, fmt.Sprintf("expire=%d", got.ExpireTime.Unix())) {
		t.Errorf("accepted=%d count=%d header=%q expiry=%v", accepted, got.SubPullCount, header, got.ExpireTime)
	}
}
