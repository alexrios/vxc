package rules

// Summaries gives every rule the first sentence of its doc comment, the text SARIF and the docs site show for it;
// a test keeps each one equal to the doc comment of the rule's type.
var Summaries = map[string]string{
	"adr-ref":         "Reports design-record ids and record-folder paths in comments and string literals, tests included.",
	"clock-seam":      "Reports time.Now, time.Since and time.Until, as calls or function values, outside app/, cmd/, main packages, tests and clock packages.",
	"deny-import":     "Reports imports that a list of the shared depguard config denies for the file.",
	"doc-comment":     "Reports missing, long or misplaced doc comments and every inline, trailing or block comment.",
	"decl-groups":     "Reports top-level import, const, type and var declarations that a file repeats or leaves ungrouped, one check per option, all off by default.",
	"env-root":        "Reports os.Getenv, os.LookupEnv and os.Environ used outside app/, cmd/, main packages, tests and test kits.",
	"file-header":     "Reports a file whose first comment does not match the configured template, naming the first difference.",
	"forbid-call":     "Reports uses of fmt.Print*, context.Background and context.TODO outside app/, cmd/ and main.go, test files included unless `tests: false`.",
	"import-policy":   "Reports an import that a policy refuses for the file, as depguard does.",
	"layout":          "Reports folders outside the port/core/service/app layout and imports that point against the layers.",
	"max-line-length": "Reports every line longer than line-length characters, each rune one and each tab tab-width, except lines starting with //go: or import and the lines of an import block.",
	"no-init":         "Reports every package-level func init() with no receiver, in test files too, as golangci-lint does.",
	"silent-skip":     "Reports x.Skip() and x.SkipNow() with no arguments, on any receiver, in _test.go files.",
	"nolint-unused":   "Reports a //nolint directive that silences nothing for a rule that ran on the file.",
	"named-result":    "Reports every named, non-blank result of a function, method or function literal with a body, unless an option exempts it.",
	"blank-assign":    "Reports an assignment directly in a function body that holds more blank identifiers than max-blank-identifiers (2 by default).",

	"regexp-on-hot-path":   "Reports regexp.Compile, MustCompile, Match, MatchString and their kin with a constant pattern inside a loop, and every regexp call in a hot function.",
	"fmt-on-hot-path":      "Reports fmt.Sprintf, Fprintf and Appendf with a constant format and no argument, and fmt.Sprintf(\"%d\" or \"%s\", x), inside a loop, and every fmt formatting call in a hot function.",
	"slice-remove-in-loop": "Reports s = append(s[:i], s[j:]...), s = slices.Delete(s, ...) and s = removeX(s, ...) inside a loop that goes on after the removal.",
}

// HelpURI returns the page of a rule on the documentation site.
func HelpURI(rule string) string {
	return "https://vxc.versatile.sh/docs/guide/linter/rules/" + rule
}
