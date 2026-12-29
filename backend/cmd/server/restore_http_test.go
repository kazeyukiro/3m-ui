//go:build linux

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/bootstrap"
)

// The real restore handler terminates its process. Exercise two complete panel
// lifetimes over loopback, with no external core, systemd or installed files.
func TestWebRestoreRestart(t *testing.T) {
	if os.Getenv("_TEST_RESTORE_SERVER") == "1" {
		os.Args = []string{"3m-ui-bin"}
		main()
		return
	}
	dir := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	controller, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		ln.Close()
		t.Fatal(err)
	}
	defer controller.Close()
	go http.Serve(controller, http.NotFoundHandler())
	t.Setenv("THREE_M_UI_MIHOMO_CONTROLLER", controller.Addr().String())
	address := ln.Addr().(*net.TCPAddr)
	ln.Close()
	configPath := filepath.Join(dir, "config.yaml")
	t.Setenv("THREE_M_UI_CONFIG", configPath)
	t.Setenv("THREE_M_UI_DATA_DIR", dir)
	t.Setenv("THREE_M_UI_LISTEN", "127.0.0.1")
	t.Setenv("THREE_M_UI_PORT", strconv.Itoa(address.Port))
	t.Setenv("THREE_M_UI_SUB_PORT", "0")
	t.Setenv("THREE_M_UI_MIHOMO_BINARY", filepath.Join(dir, "no-mihomo"))
	t.Setenv("THREE_M_UI_WEB_PATH", "/restore-test")
	t.Setenv("THREE_M_UI_ADMIN_USERNAME", "tester")
	t.Setenv("THREE_M_UI_ADMIN_PASSWORD", "")
	init, err := bootstrap.Initialize(configPath)
	if err != nil {
		t.Fatal(err)
	}
	init.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + address.String() + "/restore-test/api/v1/"
	client := http.Client{Timeout: 30 * time.Second}
	start := func() <-chan error {
		t.Helper()
		cmd := exec.Command(exe, "-test.run=^TestWebRestoreRestart$")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "_TEST_RESTORE_SERVER=1")
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait(); close(done) }()
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			<-done
		})
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); {
			if res, err := client.Get(base + "health"); err == nil {
				res.Body.Close()
				if res.StatusCode == http.StatusOK {
					return done
				}
			}
			select {
			case err := <-done:
				t.Fatalf("panel exited before readiness: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("panel did not start")
		return nil
	}
	token := ""
	request := func(method, path, content string, body io.Reader, want int) []byte {
		t.Helper()
		req, err := http.NewRequest(method, base+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if content != "" {
			req.Header.Set("Content-Type", content)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s: HTTP %d, expected %d (read: %v)", path, resp.StatusCode, want, err)
		}
		return data
	}
	authenticate := func(path string, input map[string]string) {
		t.Helper()
		raw, _ := json.Marshal(input)
		var auth struct{ Token string }
		if err := json.Unmarshal(request("POST", "auth/"+path, "application/json", bytes.NewReader(raw), 200), &auth); err != nil || auth.Token == "" {
			t.Fatalf("missing session token: %v", err)
		}
		token = auth.Token
	}
	done := start()
	authenticate("login", map[string]string{"username": init.Username, "password": init.Password})
	password := rand.Text()
	authenticate("password", map[string]string{"current_password": init.Password, "new_password": password})
	backup := request("GET", "system/backup", "", nil, 200)
	authenticate("password", map[string]string{"current_password": password, "new_password": rand.Text()})
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("database", "backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(backup); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var queued, finished struct {
		Status, Backup string
		ID             string `json:"restore_id"`
	}
	resp := request("POST", "system/backup/restore-db", writer.FormDataContentType(), &form, 202)
	if err := json.Unmarshal(resp, &queued); err != nil || queued.ID == "" || queued.Status != "queued" {
		t.Fatalf("expected queued response: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("restore shutdown: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("panel did not exit")
	}
	start()
	token = ""
	authenticate("login", map[string]string{"username": init.Username, "password": password})
	data := request("GET", "system/backup/restore-status", "", nil, 200)
	if err := json.Unmarshal(data, &finished); err != nil || finished.ID != queued.ID || finished.Status != "succeeded" || finished.Backup == "" {
		t.Fatalf("unexpected restore result %s (%v)", data, err)
	}
	info, err := os.Stat(filepath.Join(dir, "backups", finished.Backup))
	if err != nil || info.Size() == 0 {
		t.Fatalf("pre-restore backup missing: %v", err)
	}
}
