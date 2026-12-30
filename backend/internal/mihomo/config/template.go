package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// controllerSecretFileName keeps the external-controller secret stable across
// panel restarts. It lives beside the core config because both are written by
// the panel and are covered by the service unit's ReadWritePaths.
const controllerSecretFileName = ".controller_secret"

// geodataLoaderMemConservative is the core loader built for memory-constrained
// devices. It must be re-applied after user config fragments merge (see
// GenerateFinalConfig) because those fragments overwrite top-level keys and
// could otherwise put the whole GEO dataset back into resident memory.
const geodataLoaderMemConservative = "memconservative"

var (
	controllerSecretMu    sync.RWMutex
	controllerSecretValue string
	controllerSecretFile  string
)

// ControllerSecret returns the external-controller secret applied to Mihomo's
// API. Binding the controller to loopback keeps it off the public network, but
// a secret is still needed so a co-located unprivileged process cannot drive
// the REST API. The value is 32 hex chars (128 bits of entropy).
//
// The secret is persisted next to the core config and reconciled with the
// committed config.yaml on panel start. A panel restart must never rotate the
// secret underneath a still-running core: that left the traffic collector and
// routing API receiving 401 while the core kept working with the old value.
func ControllerSecret() string {
	controllerSecretMu.RLock()
	value := controllerSecretValue
	controllerSecretMu.RUnlock()
	if value != "" {
		return value
	}

	controllerSecretMu.Lock()
	defer controllerSecretMu.Unlock()
	if controllerSecretValue != "" {
		return controllerSecretValue
	}
	if persisted := readControllerSecretFile(controllerSecretFile); persisted != "" {
		controllerSecretValue = persisted
		return persisted
	}
	value = newControllerSecret()
	controllerSecretValue = value
	persistControllerSecret(controllerSecretFile, value)
	return value
}

// InitControllerSecret binds the secret store to the core config directory and
// aligns the process with the committed config.yaml before generating config.
// The committed file wins when it already contains a secret, because an
// existing core adopted on startup is still serving that value.
func InitControllerSecret(configPath string) {
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		return
	}
	file := filepath.Join(filepath.Dir(configPath), controllerSecretFileName)
	controllerSecretMu.Lock()
	controllerSecretFile = file
	controllerSecretValue = ""
	controllerSecretMu.Unlock()

	if value := secretFromConfigFile(configPath); value != "" {
		SetControllerSecret(value)
		return
	}
	if value := readControllerSecretFile(file); value != "" {
		SetControllerSecret(value)
		return
	}
	_ = ControllerSecret()
}

// SetControllerSecret pins the active secret and persists it for subsequent
// panel starts.
func SetControllerSecret(secret string) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return
	}
	controllerSecretMu.Lock()
	controllerSecretValue = secret
	file := controllerSecretFile
	controllerSecretMu.Unlock()
	persistControllerSecret(file, secret)
}

// SyncControllerSecretFromConfig aligns the in-memory secret with a config
// body that is about to become (or has just become) the committed file, such
// as when ApplyConfig rolls back to the previous config.yaml.
func SyncControllerSecretFromConfig(content string) {
	if value := secretFromYAML([]byte(content)); value != "" {
		SetControllerSecret(value)
	}
}

func newControllerSecret() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand should never fail on Linux. If it does, we still want a
		// non-empty secret rather than silently disabling auth.
		panic("mihomo/config: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func readControllerSecretFile(path string) string {
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func persistControllerSecret(path, value string) {
	if path == "" {
		return
	}
	_ = os.WriteFile(path, []byte(value+"\n"), 0600)
}

func secretFromConfigFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return secretFromYAML(raw)
}

func secretFromYAML(raw []byte) string {
	var doc struct {
		Secret string `yaml:"secret"`
	}
	if yaml.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return strings.TrimSpace(doc.Secret)
}

// CoreLowMemory reports whether the core should be configured for a
// memory-constrained host (small NAT / VPS boxes without swap).
//
// It is driven by THREE_M_UI_CORE_LOW_MEMORY rather than auto-detected so the
// decision stays visible and reversible: the installer writes it into the
// service unit, and an operator can flip it without rebuilding anything.
// Anything unset or explicitly disabling means "emit no extra keys at all".
func CoreLowMemory() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("THREE_M_UI_CORE_LOW_MEMORY"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// GetDefaultTemplate returns a deliberately minimal, localhost-safe base
// configuration. Listener definitions are appended from the database.
func GetDefaultTemplate() *MihomoConfig {
	controller := strings.TrimSpace(os.Getenv("THREE_M_UI_MIHOMO_CONTROLLER"))
	if controller == "" {
		controller = "127.0.0.1:9090"
	}
	tmpl := &MihomoConfig{
		Mode:               "rule",
		LogLevel:           "info",
		AllowLan:           false,
		IPv6:               false,
		ExternalController: controller,
		// The controller is bound to loopback, but a process-scoped random
		// secret is still applied so any co-located unprivileged process
		// cannot drive Mihomo's REST API without first reading the secret
		// from this process. Never ship a hard-coded reusable secret.
		Secret: ControllerSecret(),
		DNS: map[string]interface{}{
			"enable": false,
		},
		Proxies:     []map[string]interface{}{},
		ProxyGroups: []map[string]interface{}{},
		Rules: []string{
			// All traffic defaults to DIRECT. A redundant GEOIP rule would
			// require a network download before a clean installation can start.
			"MATCH,DIRECT",
		},
	}
	if CoreLowMemory() {
		tmpl.GeodataLoader = geodataLoaderMemConservative
	}
	return tmpl
}
