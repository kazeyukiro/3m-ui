package protocol

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
)

const (
	testSudokuServerPriv = "cXL3h_bODw_Y-JbkH-ZPltVnqIG1zJ1mYIGIktgrSIs"
	testSudokuServerPub  = "ZdaNEiBMeqKS7JNdh78ovRGTS9vWdTP0x-PKpSBbEkY"
	testSudokuUser1Priv  = "d4fxQKJGj107qGADlQJmf3dNA2q9OWGFi4xxkOmJd1g"
	testSudokuUser1Cred  = "ZgytRwLElOEv0wZIEFRBkthY5ln3eSSQPRZoyKM8NGklwm4sGurVNg"
	testSudokuUser2Priv  = "ZlBWv0s-53W8ZPiyW4KWIO-RNr53Ov-bIMFMFiCHHyI"
)

func TestSudokuCompileV1KeepsConfigKeyAndDropsDeadFields(t *testing.T) {
	cfg := map[string]interface{}{
		"key":          "v1-shared-key",
		"aead-method":  "chacha20-poly1305",
		"padding-min":  1,
		"padding-max":  15,
		"padding-rate": 0.2,
		"users":        []interface{}{},
		"udp-mode":     "",
	}
	out, err := (SudokuCompiler{}).Compile(CompileInput{
		Name: "sd", Protocol: "sudoku", Port: 8443, Config: cfg,
		Users: []UserCred{{Username: "alice", Password: "alice-pw"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["key"] != "v1-shared-key" {
		t.Fatalf("v1 key must not be replaced by user password: %v", out["key"])
	}
	for _, k := range []string{"padding-min", "padding-max", "users", "udp-mode"} {
		if _, ok := out[k]; ok {
			t.Fatalf("expected %s omitted on v1 compile, got %v", k, out[k])
		}
	}
	if out["padding-rate"] != 0.2 {
		t.Fatalf("padding-rate not preserved: %v", out["padding-rate"])
	}
}

func TestSudokuCompileV2ConvertsPrivateKeysToCredentials(t *testing.T) {
	cfg := map[string]interface{}{
		"key":         testSudokuServerPriv,
		"aead-method": "chacha20-poly1305", // v1-only, must be stripped for v2
		"table-type":  "up_ascii_down_entropy",
		"users": []interface{}{
			map[string]interface{}{"key": testSudokuUser1Priv, "alias": "alice"},
			map[string]interface{}{"key": testSudokuUser2Priv},
		},
		"httpmask": map[string]interface{}{"disable": false, "mode": "stream"}, // mode must be dropped on server v2
	}
	out, err := (SudokuCompiler{}).Compile(CompileInput{Name: "sd2", Protocol: "sudoku", Port: 8443, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if out["key"] != testSudokuServerPriv {
		t.Fatalf("server v2 key changed: %v", out["key"])
	}
	for _, k := range []string{"aead-method", "table-type", "padding-min", "padding-max"} {
		if _, ok := out[k]; ok {
			t.Fatalf("v1 field %s leaked into v2 server YAML", k)
		}
	}
	users, ok := out["users"].([]map[string]interface{})
	if !ok || len(users) != 2 {
		t.Fatalf("unexpected compiled users: %#v", out["users"])
	}
	if users[0]["key"] != testSudokuUser1Cred || users[0]["alias"] != "alice" {
		t.Fatalf("user[0] wrong: %#v", users[0])
	}
	if users[1]["key"] != "yFJI9nfPcfxO6QwGptWyOqHMaR13TjKmJ-y6mRLH6mhJyxCPla22dw" {
		t.Fatalf("user[1] credential not derived: %#v", users[1])
	}
	hm, ok := out["httpmask"].(map[string]interface{})
	if !ok || hm["disable"] != false || len(hm) != 1 {
		t.Fatalf("v2 httpmask must only carry disable, got %#v", out["httpmask"])
	}
}

func TestSudokuCompileV2ForceDropsFallback(t *testing.T) {
	out, err := (SudokuCompiler{}).Compile(CompileInput{
		Name: "force", Protocol: "sudoku", Port: 8443,
		Config: map[string]interface{}{
			"key": testSudokuServerPriv, "udp-mode": "force", "fallback": "127.0.0.1:80",
			"users": []interface{}{map[string]interface{}{"key": testSudokuUser1Priv}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["fallback"]; ok {
		t.Fatalf("fallback must be omitted when udp-mode=force")
	}
}

func TestSudokuClientProxyExtrasV1AndV2(t *testing.T) {
	v1 := map[string]interface{}{"key": "cfg-key", "enable-pure-downlink": false}
	p1, err := SudokuClientProxyExtras(v1, "alice")
	if err != nil || len(p1) != 1 || p1[0]["key"] != "cfg-key" {
		t.Fatalf("v1 extras = %#v, %v", p1, err)
	}
	if p1[0]["enable-pure-downlink"] != false {
		t.Fatalf("explicit enable-pure-downlink=false must be exported (core default is true)")
	}

	v2 := map[string]interface{}{
		"key": testSudokuServerPriv,
		"users": []interface{}{
			map[string]interface{}{"key": testSudokuUser1Priv, "alias": "alice"},
			map[string]interface{}{"key": testSudokuUser2Priv, "alias": "bob"},
		},
		"udp-mode": "off",
	}
	all, err := SudokuClientProxyExtras(v2, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("expected 2 v2 extras, got %#v %v", all, err)
	}
	bob, err := SudokuClientProxyExtras(v2, "bob")
	if err != nil || len(bob) != 1 || bob[0]["key"] != testSudokuUser2Priv || bob[0]["server-key"] != testSudokuServerPub {
		t.Fatalf("bob extras wrong: %#v %v", bob, err)
	}
	if bob[0]["udp-mode"] != "off" {
		t.Fatalf("udp-mode not exported to client: %#v", bob[0])
	}
	// Single-user config falls back to that user when alias differs.
	single := map[string]interface{}{
		"key":   testSudokuServerPriv,
		"users": []interface{}{map[string]interface{}{"key": testSudokuUser1Priv}},
	}
	one, err := SudokuClientProxyExtras(single, "panel-user")
	if err != nil || one[0]["key"] != testSudokuUser1Priv {
		t.Fatalf("single user fallback failed: %#v %v", one, err)
	}
	// Credential-only row cannot produce a client private key.
	_, err = SudokuClientProxyExtras(map[string]interface{}{
		"key":   testSudokuServerPriv,
		"users": []interface{}{map[string]interface{}{"key": testSudokuUser1Cred}},
	}, "alice")
	if err == nil || !strings.Contains(err.Error(), "private key") {
		t.Fatalf("expected credential-only export error, got %v", err)
	}
}

func TestSudokuBuildShareReturnsURIAndYAML(t *testing.T) {
	l := models.Listener{
		Name: "sd2", Protocol: "sudoku", Port: "8443", Enabled: true, PublicHost: "example.com",
		Config: `{"key":"` + testSudokuServerPriv + `","users":[{"key":"` + testSudokuUser1Priv + `","alias":"alice"}]}`,
	}
	shares, err := ExportShares(l, "example.com", []UserCred{{Username: "alice"}})
	if err != nil || len(shares) != 1 {
		t.Fatalf("ExportShares: %v (%#v)", err, shares)
	}
	s := shares[0]
	if !strings.HasPrefix(s.URI, "sudoku://example.com:8443?") || !strings.Contains(s.URI, "server-key=") {
		t.Fatalf("unexpected v2 URI: %s", s.URI)
	}
	if !strings.Contains(s.ClientYAML, "server-key: "+testSudokuServerPub) || !strings.Contains(s.ClientYAML, "key: "+testSudokuUser1Priv) {
		t.Fatalf("unexpected client YAML:\n%s", s.ClientYAML)
	}
}
