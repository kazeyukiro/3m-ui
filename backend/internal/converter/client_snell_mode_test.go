package converter

import (
	"encoding/json"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"gopkg.in/yaml.v3"
)

func TestSnellV6ModeExportedOnlyForVersion6(t *testing.T) {
	raw, _ := json.Marshal(map[string]interface{}{
		"version": 6,
		"mode":    "unshaped",
		"psk":     "1234567890123456",
	})
	l := models.Listener{Name: "snell-v6", Protocol: "snell", Port: "14443", Config: string(raw)}
	out, err := listenerToProxies(l, "127.0.0.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]interface{}
	b, _ := yaml.Marshal(out[0])
	if err := yaml.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["mode"] != "unshaped" || decoded["version"] != 6 {
		t.Fatalf("v6 mode/version not exported: %#v", decoded)
	}

	// Non-v6 configs must never emit mode (mihomo rejects it on v1-v5).
	raw5, _ := json.Marshal(map[string]interface{}{
		"version": 5,
		"mode":    "unshaped",
		"psk":     "1234567890123456",
	})
	l5 := models.Listener{Name: "snell-v5", Protocol: "snell", Port: "14444", Config: string(raw5)}
	out5, err := listenerToProxies(l5, "127.0.0.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out5[0]["mode"]; ok {
		t.Fatalf("v5 proxy must not carry mode: %#v", out5[0])
	}
}
