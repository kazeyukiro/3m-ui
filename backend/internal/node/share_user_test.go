package node

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/security"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

func TestUserScopedExport(t *testing.T) {
	security.InitCredentialKey("test-only")
	db := checkTestDB(t)
	users := user.NewService(db)
	l := models.Listener{Name: "shared", Protocol: "vless", Port: "10086", Enabled: true, PublicHost: "edge.example", Config: "{}"}
	if err := db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	var accounts []*models.ProxyUser
	for _, name := range []string{"one", "two", "unbound"} {
		u, err := users.Create(user.CreateInput{Username: name})
		if err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, u)
		if name != "unbound" {
			if err := db.Create(&models.ListenerUser{ListenerID: l.ID, ProxyUserID: u.ID}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	r := gin.New()
	r.GET("/nodes/:id/uri", NewHandler(NewService(db, "", nil), users, db).ExportNodeURI)
	get := func(query string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("/nodes/%d/uri%s", l.ID, query), nil))
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d", query, w.Code, status)
		}
		return w.Body.String()
	}
	query := func(i int) string { return fmt.Sprintf("?user_id=%d", accounts[i].ID) }
	for i := 0; i < 2; i++ {
		body := get(query(i), 200)
		var got struct {
			URI  string
			URIs []string
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil || len(got.URIs) != 1 || !strings.Contains(got.URI, accounts[i].UUID) || strings.Contains(body, accounts[1-i].UUID) {
			t.Fatalf("incorrect user scope for %d", i)
		}
	}
	get(query(2), 404)
	for _, q := range []string{"?user_id=", "?user_id=0", "?user_id=bad", "?user_id=1&user_id=2"} {
		get(q, 400)
	}
	if err := db.Model(accounts[0]).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	get(query(0), 404)
	if err := db.Where("listener_id = ? AND proxy_user_id = ?", l.ID, accounts[1].ID).Delete(&models.ListenerUser{}).Error; err != nil {
		t.Fatal(err)
	}
	get(query(1), 404)
}
