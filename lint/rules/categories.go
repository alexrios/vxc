package rules

import "github.com/versatile-sh/vxc/kit/config"

// Categories gives every rule one category: correctness, suspicious, style, perf, restriction or pedantic, as defined in
// docs/configuration.md. No rule is in correctness yet; the perf rules are off unless a file or -rules turns them on.
var Categories = map[string]string{
	"doc-comment":     "style",
	"adr-ref":         "pedantic",
	"clock-seam":      "suspicious",
	"silent-skip":     "suspicious",
	"env-root":        "suspicious",
	"layout":          "restriction",
	"no-init":         "restriction",
	"forbid-call":     "restriction",
	"deny-import":     "restriction",
	"import-policy":   "restriction",
	"nolint-unused":   "pedantic",
	"max-line-length": "pedantic",
	"blank-assign":    "pedantic",
	"named-result":    "style",
	"decl-groups":     "style",
	"file-header":     "style",

	"slice-remove-in-loop": "perf",
	"regexp-on-hot-path":   "perf",
	"fmt-on-hot-path":      "perf",
}

// Presets are the built-in configs that extends can name.
var Presets = map[string]string{
	"vxc:recommended": "categories:\n  correctness: error\n  suspicious: error\n  style: warn\n  perf: warn\n  restriction: off\n  pedantic: off\n",
}

// Settings are the keys of the settings map that rules can read, with their kind.
var Settings = map[string]config.Kind{
	"module-prefixes": config.Strings,
}
