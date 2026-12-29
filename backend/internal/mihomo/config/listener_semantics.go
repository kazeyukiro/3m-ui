package config

import (
	"fmt"
	"strings"
)

// validateListenerSemantics applies the protocol rules that the JSON schema
// cannot express: value ranges, fields that only work on one protocol version
// and combinations the core rejects at startup. Keeping them here means the
// panel refuses a bad listener with a readable message instead of writing a
// configuration that fails on apply.
func validateListenerSemantics(protocol string, values map[string]interface{}) error {
	switch protocol {
	case "snell":
		return validateSnellListener(values)
	case "naive":
		return ValidateNaiveListenerConfig(values)
	case "sudoku":
		return ValidateSudokuListenerConfig(values)
	case "tsubasa":
		return ValidateTsubasaListenerConfig(values)
	default:
		return nil
	}
}

func validateSnellListener(values map[string]interface{}) error {
	// The official listener defaults to version 4 when the field is omitted.
	version := int64(4)
	if v, ok := optionNumber(values["version"]); ok {
		version = v
	}
	if version < 1 || version > 6 {
		return fmt.Errorf("snell inbound version must be between 1 and 6")
	}

	psk, _ := values["psk"].(string)
	if strings.TrimSpace(psk) != "" {
		if version == 6 && (len(psk) < 12 || len(psk) > 255) {
			return fmt.Errorf("snell v6 psk length must be between 12 and 255 bytes")
		}
	} else {
		return fmt.Errorf("snell inbound requires psk")
	}

	mode, _ := values["mode"].(string)
	mode = strings.TrimSpace(mode)
	if version != 6 {
		if mode != "" {
			return fmt.Errorf("snell inbound mode is only supported on version 6")
		}
	} else if mode != "" && mode != "default" && mode != "unshaped" && mode != "unsafe-raw" {
		return fmt.Errorf("snell v6 mode must be one of default, unshaped, unsafe-raw")
	}

	if obfs, ok := values["obfs-opts"].(map[string]interface{}); ok && len(obfs) > 0 {
		obfsMode, _ := obfs["mode"].(string)
		obfsMode = strings.TrimSpace(obfsMode)
		if version == 6 && obfsMode != "" {
			return fmt.Errorf("snell version 6 does not support obfs mode %s", obfsMode)
		}
		if obfsMode != "" && obfsMode != "http" && obfsMode != "tls" {
			return fmt.Errorf("snell inbound obfs mode must be one of http, tls")
		}
	}

	enabled := 0
	for _, key := range []string{"shadow-tls", "res-tls", "jls-config"} {
		wrapper, ok := values[key].(map[string]interface{})
		if !ok {
			continue
		}
		if on, _ := wrapper["enable"].(bool); on {
			enabled++
		}
	}
	if enabled > 1 {
		return fmt.Errorf("shadow-tls, res-tls and jls-config are mutually exclusive")
	}
	return nil
}
