package router_test

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/kazeyukiro/3m-ui/backend/internal/router"
)

type countingFS struct {
	inner fs.FS
	reads atomic.Int64
}

func (c *countingFS) Open(name string) (fs.File, error) {
	return c.inner.Open(name)
}

func (c *countingFS) ReadFile(name string) ([]byte, error) {
	c.reads.Add(1)
	return fs.ReadFile(c.inner, name)
}

func TestFrontendGzipCacheSkipsRepeatReads(t *testing.T) {
	gin.SetMode(gin.TestMode)
	script := []byte(strings.Repeat("console.log('frontend asset');\n", 4096))
	files := &countingFS{inner: fstest.MapFS{
		"web/dist/index.html":               &fstest.MapFile{Data: []byte("<!doctype html><title>panel</title>")},
		"web/dist/assets/index-Abcd123_.js": &fstest.MapFile{Data: script},
	}}
	r := gin.New()
	router.MountFrontend(r, files, "")
	afterMount := files.reads.Load()

	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/assets/index-Abcd123_.js", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	first := get()
	if first.Code != 200 || first.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("first gzip response: %d %v", first.Code, first.Header())
	}
	if !strings.Contains(first.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("gzip response missing Vary: %v", first.Header())
	}
	afterFirst := files.reads.Load()
	second := get()
	if second.Code != 200 || second.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("cached gzip response: %d %v", second.Code, second.Header())
	}
	if files.reads.Load() != afterFirst {
		t.Fatalf("cached gzip response re-read the asset: reads %d -> %d (mount reads %d)", afterFirst, files.reads.Load(), afterMount)
	}

	plainReq := httptest.NewRequest(http.MethodGet, "/assets/index-Abcd123_.js", nil)
	plain := httptest.NewRecorder()
	r.ServeHTTP(plain, plainReq)
	if plain.Code != 200 || plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("identity response: %d %v", plain.Code, plain.Header())
	}
	if !strings.Contains(plain.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("identity response missing Vary: %v", plain.Header())
	}
}
