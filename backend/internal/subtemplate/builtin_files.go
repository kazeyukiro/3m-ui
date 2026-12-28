package subtemplate

import "embed"

//go:embed builtins/*.yaml
var builtinFiles embed.FS

// externalBuiltins maps built-in template IDs to adapted upstream Mihomo
// profiles shipped with the binary. The adapters keep standard Mihomo keys,
// replace include-all / use with include-all-proxies, rewrite JS-only regexps
// to Go RE2, and isolate rule-provider cache directories per template.
var externalBuiltins = map[string]string{
	"builtin-myclash": "builtins/myclash.yaml",
	"builtin-echs":    "builtins/echs.yaml",
	"builtin-yixuan":  "builtins/yixuan.yaml",
}
