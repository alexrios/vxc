package typed

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func parsed(t *testing.T, src string) []*ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "a.go", "package a\n\n"+src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return []*ast.File{f}
}

func TestThePrintfPreScanFlagsEveryShapeOfWrapperPrintfAccepts(t *testing.T) {
	cases := map[string]string{
		"function":               "func F(format string, args ...any) { fmt.Printf(format, args...) }",
		"print-like":             "func F(args ...any) { fmt.Print(args...) }",
		"interface{} spelling":   "func F(format string, args ...interface{}) { fmt.Printf(format, args...) }",
		"method":                 "func (T) F(format string, args ...any) { fmt.Printf(format, args...) }",
		"pointer method":         "func (t *T) F(format string, args ...any) { t.g(format, args...) }",
		"generic function":       "func F[T any](v T, format string, args ...any) { fmt.Printf(format, args...) }",
		"indirect through call":  "func A(format string, args ...any) { B(format, args...) }",
		"alias in a package":     "func F(format string, args ...pkg.Any) { fmt.Printf(format, args...) }",
		"alias declared here":    "type Any = any\n\nfunc F(format string, args ...Any) { fmt.Printf(format, args...) }",
		"generic alias":          "func F(format string, args ...Any[int]) { fmt.Printf(format, args...) }",
		"parenthesised element":  "func F(format string, args ...(any)) { fmt.Printf(format, args...) }",
		"embedded empty":         "func F(format string, args ...interface{ any }) { fmt.Printf(format, args...) }",
		"forward in a closure":   "func F(format string, args ...any) { func() { fmt.Printf(format, args...) }() }",
		"forward in a go stmt":   "func F(format string, args ...any) { go fmt.Printf(format, args...) }",
		"forward not at the end": "func F(args ...any) { g(args, 1); h(args) }",
		"var of a literal":       "var F = func(format string, args ...any) { fmt.Printf(format, args...) }",
		"field of a literal":     "func init() { s.F = func(format string, args ...any) { fmt.Printf(format, args...) } }",
		"interface method":       "type L interface{ Logf(format string, args ...any) }",
		"interface print-like":   "type L interface{ Log(args ...interface{}) }",
		"unnamed interface arg":  "type L interface{ Log(string, ...any) }",
		"shadowed string":        "type string = any\n\nfunc F(format string, args ...string) { fmt.Printf(format, args...) }",
		"nested interface":       "var v struct{ L interface{ Logf(format string, args ...any) } }",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if !wrapperCandidate(parsed(t, src)) {
				t.Errorf("a wrapper printf accepts is not a candidate:\n%s", src)
			}
		})
	}
}

func TestThePrintfPreScanLeavesAlonePackagesThatCannotExportAWrapper(t *testing.T) {
	cases := map[string]string{
		"no variadic":           "func F(format string, args []any) { fmt.Printf(format, args) }",
		"variadic strings":      "func F(format string, args ...string) { g(format, args...) }",
		"variadic ints":         "func F(args ...int) { g(args...) }",
		"variadic error":        "func F(args ...error) { g(args...) }",
		"variadic pointers":     "func F(args ...*T) { g(args...) }",
		"variadic funcs":        "func F(args ...func()) { g(args...) }",
		"variadic slices":       "func F(args ...[]any) { g(args...) }",
		"variadic maps":         "func F(args ...map[string]any) { g(args...) }",
		"variadic non-empty":    "func F(args ...interface{ M() }) { g(args...) }",
		"any never forwarded":   "func F(format string, args ...any) { _ = format; _ = args }",
		"forward of another":    "func F(format string, args ...any) { other := 1; g(format, other) }",
		"unnamed parameter":     "func F(string, ...any) {}",
		"blank parameter":       "func F(format string, _ ...any) { g(format) }",
		"declaration only":      "func F(format string, args ...any)",
		"interface no variadic": "type L interface{ Logf(format string, args []any) }",
		"interface with ints":   "type L interface{ Sum(args ...int) }",
		"embedded interface":    "type L interface{ io.Reader }",
		"slice of ints":         "func F(args ...int) int { return len(args) }",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if wrapperCandidate(parsed(t, src)) {
				t.Errorf("a package with no wrapper is a candidate:\n%s", src)
			}
		})
	}
}

func writeScanFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func scanGraph(t *testing.T, dir string, patterns []string, scan bool) *graph {
	t.Helper()
	as, err := Select([]string{"atomic", "bools", "buildtag", "directive", "errorsas", "ifaceassert", "nilfunc", "printf", "slog", "stdversion", "stringintconv", "tests"})
	if err != nil {
		t.Fatal(err)
	}
	levers := AllLevers()
	levers.PrintfScan = scan
	opts := Options{Dir: dir, Patterns: patterns, Analyzers: as, Loader: GoList{}, Workers: 4, Version: "v1", Levers: levers}
	env, pkgs, err := opts.Loader.Load(t.Context(), dir, patterns)
	if err != nil {
		t.Fatal(err)
	}
	g, errs := newGraph(env, pkgs, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	g.scanPrintf(4)
	return g
}

func modes(g *graph) map[string]mode {
	out := map[string]mode{}
	for _, n := range g.nodes {
		out[n.pkg.Path()] = n.mode
	}
	return out
}

func TestThePreScanTypeChecksOnlyTheDependenciesThatMayHoldAWrapper(t *testing.T) {
	dir := t.TempDir()
	writeScanFile(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo 1.26\n")
	files := map[string]string{
		"chain/a/a.go": "package a\n\nimport \"example.com/m/chain/b\"\n\nfunc A(format string, args ...any) { b.B(format, args...) }\n",
		"chain/b/b.go": "package b\n\nimport \"fmt\"\n\nfunc B(format string, args ...interface{}) string { return fmt.Sprintf(format, args...) }\n",
		"method/m.go":  "package method\n\nimport \"fmt\"\n\ntype L struct{}\n\nfunc (L) Logf(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"literal/l.go": "package literal\n\nimport \"fmt\"\n\nvar Logf = func(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"iface/i.go":   "package iface\n\ntype Logger interface{ Logf(format string, args ...any) }\n",
		"plain/p.go":   "package plain\n\nfunc P(format string, args ...any) int { _ = args; return len(format) }\n",
		"strs/s.go":    "package strs\n\nfunc S(args ...string) []string { return append([]string(nil), args...) }\n",
		"nothing/n.go": "package nothing\n\nfunc N() int { return 1 }\n",
		"root/root.go": "package root\n\nimport (\n\t\"example.com/m/chain/a\"\n\t\"example.com/m/iface\"\n\t\"example.com/m/literal\"\n\t\"example.com/m/method\"\n\t\"example.com/m/nothing\"\n\t\"example.com/m/plain\"\n\t\"example.com/m/strs\"\n)\n\nvar _ iface.Logger = method.L{}\n\nfunc R() int {\n\ta.A(\"%d\", \"x\")\n\tliteral.Logf(\"%d\", \"x\")\n\treturn nothing.N() + plain.P(\"\") + len(strs.S())\n}\n",
	}
	for name, body := range files {
		writeScanFile(t, filepath.Join(dir, name), body)
	}
	off := modes(scanGraph(t, dir, []string{"./root"}, false))
	g := scanGraph(t, dir, []string{"./root"}, true)
	on := modes(g)
	for _, p := range []string{"chain/a", "chain/b", "method", "literal", "iface"} {
		if on["example.com/m/"+p] != modeFacts {
			t.Errorf("%s may export a printf wrapper and was left at mode %s", p, on["example.com/m/"+p])
		}
	}
	for _, p := range []string{"plain", "strs", "nothing"} {
		if on["example.com/m/"+p] != modeSig {
			t.Errorf("%s exports no printf wrapper and was checked for facts", p)
		}
	}
	for p, m := range off {
		if m == modeFacts && on[p] == modeSig && strings.HasPrefix(p, "example.com/m/") && !slices.Contains([]string{"plain", "strs", "nothing"}, strings.TrimPrefix(p, "example.com/m/")) {
			t.Errorf("%s was demoted", p)
		}
	}
	wantFacts := 0
	for _, m := range on {
		if m == modeFacts {
			wantFacts++
		}
	}
	if g.stats.Facts != wantFacts || g.stats.Skipped == 0 || g.stats.Facts+g.stats.Skipped != countMode(off, modeFacts) {
		t.Errorf("stats facts %d skipped %d, facts-mode packages %d before and %d after", g.stats.Facts, g.stats.Skipped, countMode(off, modeFacts), wantFacts)
	}
}

func countMode(m map[string]mode, want mode) int {
	n := 0
	for _, got := range m {
		if got == want {
			n++
		}
	}
	return n
}

func TestEveryPackageThatExportsAPrintfFactIsACandidateOfThePreScan(t *testing.T) {
	dir := t.TempDir()
	writeScanFile(t, filepath.Join(dir, "go.mod"), "module example.com/std\n\ngo 1.26\n")
	std := []string{"archive/tar", "bufio", "bytes", "context", "crypto/tls", "database/sql", "encoding/json", "errors", "flag", "fmt", "go/types", "html/template", "io", "log", "log/slog", "math/big", "net/http", "net/http/httptest", "net/rpc", "os", "os/exec", "reflect", "regexp", "runtime/trace", "strings", "sync", "testing", "testing/fstest", "text/template", "time"}
	var b strings.Builder
	b.WriteString("package std\n\nimport (\n")
	for _, p := range std {
		b.WriteString("\t_ \"" + p + "\"\n")
	}
	b.WriteString(")\n")
	writeScanFile(t, filepath.Join(dir, "std.go"), b.String())
	g := scanGraph(t, dir, []string{"./..."}, false)
	if errs, err := g.compileCgo(t.Context()); len(errs) > 0 || err != nil {
		t.Fatal(errs, err)
	}
	g.schedule(t.Context(), 4)
	wrappers := 0
	for _, n := range g.nodes {
		if len(n.records.Heads) == 0 {
			continue
		}
		wrappers++
		if !n.mayWrapPrintf() {
			t.Errorf("%s exports %d printf facts and the pre-scan does not flag it", n.pkg.ID, len(n.records.Heads))
		}
	}
	t.Logf("%d of %d packages export printf facts", wrappers, len(g.nodes))
	if wrappers == 0 {
		t.Fatal("no standard package exports a printf wrapper fact; the corpus proves nothing")
	}
}

func TestNoPrintfWrapperOfARealModuleGraphIsMissedByThePreScan(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	g := scanGraph(t, root, []string{"./..."}, false)
	if errs, err := g.compileCgo(t.Context()); len(errs) > 0 || err != nil {
		t.Fatal(errs, err)
	}
	g.schedule(t.Context(), 4)
	wrappers := 0
	for _, n := range g.nodes {
		if len(n.records.Heads) == 0 {
			continue
		}
		wrappers++
		if !n.mayWrapPrintf() {
			t.Errorf("%s exports %d printf facts and the pre-scan does not flag it", n.pkg.ID, len(n.records.Heads))
		}
	}
	if wrappers == 0 {
		t.Fatal("no package of the module graph exports a printf wrapper fact; the corpus proves nothing")
	}
	t.Logf("%d of %d packages export printf facts", wrappers, len(g.nodes))
}
