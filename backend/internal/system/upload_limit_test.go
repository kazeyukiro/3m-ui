package system

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRestoreDatabaseRejectsOversizedPreamble(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	h := NewHandler(nil).WithBackupPaths(filepath.Join(dir, "panel.db"), "")
	r := gin.New()
	r.POST("/restore", h.RestoreDatabase)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormField("note")
	if err != nil {
		t.Fatal(err)
	}
	// Larger than the restore cap plus multipart overhead, and placed before
	// the database part so the old reader consumed it without a limit.
	chunk := bytes.Repeat([]byte("a"), 1<<20)
	for written := 0; written < int(maxRestoreUploadBytes)+1; written += len(chunk) {
		if _, err := part.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/restore", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d body %s, want 413", rec.Code, rec.Body.String())
	}
}
