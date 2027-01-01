package subpage

import (
	"regexp"
	"strings"
	"testing"
)

// TestDefaultTemplateThemeSupport checks the redesigned built-in page keeps
// every interactive hook of the previous page and adds light/dark theming:
// follow prefers-color-scheme by default, manual toggle persisted in
// localStorage, applied before first paint by a head script.
func TestDefaultTemplateThemeSupport(t *testing.T) {
	out := string(renderTestPage(t))
	for _, want := range []string{
		`<meta name="color-scheme" content="light dark">`,
		`@media (prefers-color-scheme: dark)`,
		`:root:not([data-theme="light"])`,
		`:root[data-theme="dark"]`,
		`id="themeToggle"`,
		`localStorage.getItem("3m-ui-sub-theme")`,
		`localStorage.setItem("3m-ui-sub-theme", p)`,
		// Existing hooks the page script and features rely on.
		`id="lang-zh"`, `id="lang-en"`, `id="copySub"`, `id="copyV2ray"`, `id="copyAll"`,
		`id="barFill"`, `id="histCard"`, `id="histRanges"`, `id="histInterval"`, `id="histChartWrap"`,
		`id="toast"`, `data-deeplink="Clash / Mihomo"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q", want)
		}
	}
	// The head theme script must run before the stylesheet so a saved choice
	// does not flash the system theme.
	head := out[:strings.Index(out, "</head>")]
	if strings.Index(head, "3m-ui-sub-theme") < 0 || strings.Index(head, "3m-ui-sub-theme") > strings.Index(head, "<style>") {
		t.Error("theme bootstrap script must be in <head> before <style>")
	}
	// Self-contained: no external scripts, stylesheets or fonts.
	if regexp.MustCompile(`(?i)<(script|link)[^>]+(src|href)=["']?(https?:)?//`).MatchString(out) {
		t.Error("page references an external script or stylesheet")
	}
	if strings.Contains(out, "@import") {
		t.Error("page imports external CSS")
	}
}

// TestDefaultTemplateEscapesUserContent keeps the html/template escaping of
// operator- and user-controlled strings.
func TestDefaultTemplateEscapesUserContent(t *testing.T) {
	tpl, err := loadTemplate("")
	if err != nil {
		t.Fatalf("loadTemplate: %v", err)
	}
	vm := testViewModel()
	vm.Username = `<script>alert(1)</script>`
	vm.PageTitle = `"><img src=x onerror=alert(2)>`
	vm.URIItems[0].Name = `<b>x</b>`
	var buf strings.Builder
	if err := tpl.Execute(&buf, vm); err != nil {
		t.Fatalf("execute: %v", err)
	}
	out := buf.String()
	for _, bad := range []string{`<script>alert(1)</script>`, `<img src=x onerror=alert(2)>`, `<b>x</b>`} {
		if strings.Contains(out, bad) {
			t.Errorf("unescaped content rendered: %q", bad)
		}
	}
	if !strings.Contains(out, `&lt;script&gt;alert(1)&lt;/script&gt;`) {
		t.Error("username not HTML-escaped")
	}
}
