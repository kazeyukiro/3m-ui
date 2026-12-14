package mihomo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

// A listener that demands mTLS cannot be probed when the checker has no
// client certificate. That is an unknown result, not a node failure: the
// isolated client must never run and the badge must not turn red.
func TestConnectionCheckClientCertificateRequiredIsUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "listeners:\n  - name: mtls\n    type: vless\n    port: 40610\n    listen: 0.0.0.0\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{pm: &ProcessManager{pid: os.Getpid()}, cm: NewConfigManager(path)}
	l := models.Listener{
		Name: "mtls", Protocol: "vless", Port: "40610", BindAddress: "0.0.0.0", Enabled: true,
		Config: `{"client-auth-type":"require-and-verify"}`,
	}
	result := svc.CheckConnection(context.Background(), l, func() (string, error) {
		return "", errors.New("client certificate required")
	}, false)
	check := result.ConnectionCheck
	if check == nil {
		t.Fatal("missing check result")
	}
	if check.State != "unknown" || check.Reason != "client_certificate_required" {
		t.Fatalf("expected unknown/client_certificate_required, got %+v", check)
	}
	if len(check.Steps) != 1 || check.Steps[0].Name != "client_config" ||
		check.Steps[0].State != "unknown" || check.Steps[0].Reason != "client_certificate_required" {
		t.Fatalf("unexpected steps: %+v", check.Steps)
	}
}

// Other export errors still report a failed client_config step.
func TestConnectionCheckExportFailureStaysFailed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "listeners:\n  - name: plain\n    type: vless\n    port: 40611\n    listen: 0.0.0.0\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{pm: &ProcessManager{pid: os.Getpid()}, cm: NewConfigManager(path)}
	l := models.Listener{
		Name: "plain", Protocol: "vless", Port: "40611", BindAddress: "0.0.0.0", Enabled: true, Config: `{}`,
	}
	result := svc.CheckConnection(context.Background(), l, func() (string, error) {
		return "", errors.New("no active credentials")
	}, false)
	check := result.ConnectionCheck
	if check == nil || check.Reason != "no_active_credentials" || check.Steps[0].State != "failed" {
		t.Fatalf("unexpected export failure result: %+v", check)
	}
}
