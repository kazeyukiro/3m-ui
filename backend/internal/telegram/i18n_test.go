package telegram

import (
	"encoding/xml"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var messageVerbs = regexp.MustCompile(`%%|%s|%d|%\.[01]f`)

// Check the raw catalogs first. Looking only at Tr's output would let English
// fallback mask missing translations, including all of the alerts in #119.
func TestTelegramI18nCatalogs(t *testing.T) {
	if len(SupportedBotLangs) != 18 || len(botMessages) != len(SupportedBotLangs) {
		t.Fatalf("unexpected supported languages or catalogs: %v (%d catalogs)", SupportedBotLangs, len(botMessages))
	}
	seen := make(map[string]bool)
	for _, lang := range SupportedBotLangs {
		if seen[lang] || NormalizeLang(lang) != lang {
			t.Fatalf("duplicate or invalid language %q", lang)
		}
		seen[lang] = true
		t.Run(lang, func(t *testing.T) {
			catalog := botMessages[lang]
			if len(catalog) != len(messagesEn) {
				t.Errorf("got %d keys, want %d", len(catalog), len(messagesEn))
			}
			for key, en := range messagesEn {
				text := catalog[key]
				if strings.TrimSpace(text) == "" || text == key || Tr(lang, key) != text {
					t.Errorf("%s: missing or unreachable translation", key)
					continue
				}
				want := messageVerbs.FindAllString(en, -1)
				if got := messageVerbs.FindAllString(text, -1); !slices.Equal(got, want) || strings.Contains(messageVerbs.ReplaceAllString(text, ""), "%") {
					t.Errorf("%s: format mismatch: %q, expected verbs %q", key, text, want)
					continue
				}
				var args []any
				for _, verb := range want {
					switch verb {
					case "%s":
						args = append(args, "example")
					case "%d":
						args = append(args, 80)
					case "%.0f", "%.1f":
						args = append(args, 97.3)
					}
				}
				rendered := Trf(lang, key, args...)
				if rendered != fmt.Sprintf(text, args...) || strings.Contains(rendered, "%!") {
					t.Errorf("%s: invalid formatted message %q", key, rendered)
				}
				// Telegram parses HTML. Reject unescaped ampersands and broken markup.
				if err := xml.Unmarshal([]byte("<message>"+rendered+"</message>"), &struct{}{}); err != nil {
					t.Errorf("%s: invalid markup: %v", key, err)
				}
			}
			if lang != "en" {
				for _, key := range []string{"user_welcome", "n_cpu_high", "n_login_ok", "n_report_title", "n_daily_digest"} {
					if catalog[key] == messagesEn[key] {
						t.Errorf("%s: expected a native translation", key)
					}
				}
			}
		})
	}
}

// A key omitted from every catalog would pass a comparison against English.
// Check the actual calls as well, including the number of formatting arguments.
func TestTelegramI18nCallSites(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	calls := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok || (fn.Name != "Tr" && fn.Name != "Trf") {
				return true
			}
			calls++
			pos := fset.Position(call.Pos())
			lit, ok := call.Args[1].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: expected a literal translation key", pos)
				return true
			}
			key, err := strconv.Unquote(lit.Value)
			pattern, ok := messagesEn[key]
			if err != nil || !ok {
				t.Errorf("%s: missing English key %q", pos, key)
				return true
			}
			count := 0
			for _, verb := range messageVerbs.FindAllString(pattern, -1) {
				if verb != "%%" {
					count++
				}
			}
			if got := len(call.Args) - 2; got != count {
				t.Errorf("%s: %s expects %d arguments, got %d", pos, key, count, got)
			}
			return true
		})
	}
	if calls == 0 {
		t.Fatal("no Telegram translations checked")
	}
}

func TestTelegramI18nFallback(t *testing.T) {
	// Simulate an incomplete locale without editing the real translations.
	original := botMessages["ru"]
	catalog := maps.Clone(original)
	botMessages["ru"] = catalog
	t.Cleanup(func() { botMessages["ru"] = original })
	delete(catalog, "n_report_title")
	if got := Tr("ru", "n_report_title"); got != messagesEn["n_report_title"] {
		t.Errorf("missing label: %q", got)
	}
	want := Trf("en", "n_cpu_high", 97.3, 80)
	for _, bad := range []string{"", "   ", "%s", "%.1f%% %", "%d%%", "%.1f%% %d%% %s"} {
		catalog["n_cpu_high"] = bad
		if got := Trf("ru", "n_cpu_high", 97.3, 80); got != want {
			t.Errorf("bad template %q: %q", bad, got)
		}
	}
	if got := Trf("unsupported", "n_cpu_high", 97.3, 80); got != want {
		t.Errorf("unknown language: %q", got)
	}
	for _, got := range []string{
		Tr("ru", "missing_key"),
		Trf("ru", "missing_key", "private"),
		Trf("ru", "n_login_ok", "private"),
		Trf("ru", "n_login_ok", "private", "ip", "now", "extra"),
		Trf("ru", "n_cpu_high", "private", 80),
	} {
		if got != catalog["message_unavailable"] {
			t.Errorf("unsafe fallback: %q", got)
		}
	}
	if got := Trf("ru", "n_login_ok", "ok%!test", "ip", "now"); !strings.Contains(got, "ok%!test") {
		t.Errorf("corrupted literal percent in username: %q", got)
	}
}

func TestTelegramI18nRussianCPU(t *testing.T) {
	for _, lang := range []string{"ru", "ru-RU", " RU_ru "} {
		got := Trf(lang, "n_cpu_high", 97.3, 80)
		if !strings.Contains(got, "процессор") || !strings.Contains(got, "97.3%") || !strings.Contains(got, "80%") || strings.Contains(got, "%!") {
			t.Errorf("%s: broken CPU alert: %q", lang, got)
		}
	}
}
