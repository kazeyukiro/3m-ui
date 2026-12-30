package telegram

import (
	"fmt"
	"strings"
)

// Supported bot language codes (aligned with the panel's 18 locales).
var SupportedBotLangs = []string{
	"en", "zh-CN", "zh-TW", "ja", "ko", "es", "fr", "de", "ru",
	"pt-BR", "vi", "id", "th", "tr", "ar", "hi", "pl", "uk",
}

// NormalizeLang maps panel / settings values onto SupportedBotLangs.
func NormalizeLang(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "en"
	}
	low := strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	switch low {
	case "zh", "zh-cn", "cn", "chinese":
		return "zh-CN"
	case "zh-tw", "zh-hk", "tw", "hk":
		return "zh-TW"
	case "pt", "pt-br", "pt_br":
		return "pt-BR"
	case "jp":
		return "ja"
	case "ua":
		return "uk"
	}
	for _, code := range SupportedBotLangs {
		if strings.EqualFold(code, s) || strings.EqualFold(code, low) {
			return code
		}
	}
	// Prefix match e.g. en-US → en
	for _, code := range SupportedBotLangs {
		if strings.HasPrefix(low, strings.ToLower(code)+"-") || strings.HasPrefix(low, strings.ToLower(code)+"_") {
			return code
		}
	}
	return "en"
}

// Keep each catalog independent. Copying English entries into other languages
// would hide untranslated keys from the checks in i18n_test.go.
var botMessages = map[string]map[string]string{
	"en":    messagesEn,
	"zh-CN": messagesZhCN,
	"zh-TW": messagesZhTW,
	"ja":    messagesJa,
	"ko":    messagesKo,
	"es":    messagesEs,
	"fr":    messagesFr,
	"de":    messagesDe,
	"ru":    messagesRu,
	"pt-BR": messagesPtBR,
	"vi":    messagesVi,
	"id":    messagesId,
	"th":    messagesTh,
	"tr":    messagesTr,
	"ar":    messagesAr,
	"hi":    messagesHi,
	"pl":    messagesPl,
	"uk":    messagesUk,
}

// Tr falls back to English. Never expose an internal key to a chat.
func Tr(lang, key string) string {
	local := botMessages[NormalizeLang(lang)]
	if text := local[key]; strings.TrimSpace(text) != "" {
		return text
	}
	if text := messagesEn[key]; strings.TrimSpace(text) != "" {
		return text
	}
	return unavailable(local)
}

func unavailable(local map[string]string) string {
	if text := local["message_unavailable"]; strings.TrimSpace(text) != "" {
		return text
	}
	return messagesEn["message_unavailable"]
}

// Trf checks the template before formatting. A missing or broken translation
// must never send fmt diagnostics (which may include argument values) to a chat.
func Trf(lang, key string, args ...any) string {
	local := botMessages[NormalizeLang(lang)]
	for _, pattern := range []string{local[key], messagesEn[key]} {
		if strings.TrimSpace(pattern) != "" && validMessageArgs(pattern, args) {
			return fmt.Sprintf(pattern, args...)
		}
	}
	return unavailable(local)
}

// Only the simple, positional verbs used by the catalogs are supported.
// Inspect the template, not the output: user-provided text may contain "%!".
func validMessageArgs(pattern string, args []any) bool {
	for {
		_, rest, found := strings.Cut(pattern, "%")
		if !found {
			return len(args) == 0
		}
		if strings.HasPrefix(rest, "%") {
			pattern = rest[1:]
			continue
		}
		if len(args) == 0 {
			return false
		}
		switch args[0].(type) {
		case string:
			pattern, found = strings.CutPrefix(rest, "s")
		case int, int64:
			pattern, found = strings.CutPrefix(rest, "d")
		case float64:
			pattern, found = strings.CutPrefix(rest, ".1f")
			if !found {
				pattern, found = strings.CutPrefix(rest, ".0f")
			}
		default:
			return false
		}
		if !found {
			return false
		}
		args = args[1:]
	}
}
