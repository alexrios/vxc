package main

import (
	"bytes"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const hostSource = `package host

import (
	"fmt"
	"strconv"

	plain "example.org/plain"
	"example.org/flagged/pkg/analyzer"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host/internal/shared"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

var Linters = []Linter{
	named("plain", plain.Analyzer),
	named("built", plain.NewAnalyzer(plain.Config{})),
	checked("flagged", flaggedLinter),
	configurable("warned", warnedLinter),
	odd(),
}

func flaggedLinter(s typedapi.FlaggedSettings) (*analysis.Analyzer, error) {
	a := analyzer.New()
	if err := a.Flags.Set("deep", strconv.FormatBool(shared.Or(s.Deep, true))); err != nil {
		return nil, err
	}
	return a, nil
}

var warnedFlags = &globalFlags{upstream: analyzer.Analyzer}

func warnedLinter(s typedapi.WarnedSettings) *analysis.Analyzer {
	if s.Mode == "" {
		fmt.Fprintf(shared.Warnings, "warned: no mode\n")
	}
	return warnedFlags.with(shared.Workdir)
}
`

const hostFlags = `package host

import "golang.org/x/tools/go/analysis"

type globalFlags struct{ upstream *analysis.Analyzer }

func (g *globalFlags) with(string) *analysis.Analyzer { return g.upstream }

func unrelated() {}
`

func hostDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range map[string]string{"host.go": hostSource, "globalflags.go": hostFlags, "host_test.go": "package host\n\nfunc broken( {"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTheHostedAdapterIsFoundWithItsUpstreamAndItsCode(t *testing.T) {
	pkg, err := loadHost(hostDir(t))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := pkg.linter("plain")
	if err != nil || plain.kind != "named" || plain.upstream != "example.org/plain" || plain.expr != "Analyzer" {
		t.Fatalf("plain = %+v, %v", plain, err)
	}
	built, err := pkg.linter("built")
	if err != nil || built.expr != "NewAnalyzer(Config{})" {
		t.Fatalf("built = %+v, %v", built, err)
	}
	flagged, err := pkg.linter("flagged")
	if err != nil || flagged.kind != "checked" || flagged.upstream != "example.org/flagged/pkg/analyzer" || flagged.settings != "typedapi.FlaggedSettings" || !flagged.or {
		t.Fatalf("flagged = %+v, %v", flagged, err)
	}
	code := strings.Join(flagged.decls, "\n")
	for _, want := range []string{"a := New()", "strconv.FormatBool(or(s.Deep, true))"} {
		if !strings.Contains(code, want) {
			t.Errorf("no %q in the code of flagged:\n%s", want, code)
		}
	}
	if strings.Contains(code, "unrelated") || strings.Contains(code, "globalFlags") {
		t.Errorf("flagged took code it does not use:\n%s", code)
	}
	warned, err := pkg.linter("warned")
	if err != nil {
		t.Fatal(err)
	}
	code = strings.Join(warned.decls, "\n")
	for _, want := range []string{"type globalFlags struct", "func (g *globalFlags) with(", "var warnedFlags = &globalFlags{upstream: Analyzer}", "if s.Mode == \"\" {\n\t}"} {
		if !strings.Contains(code, want) {
			t.Errorf("no %q in the code of warned:\n%s", want, code)
		}
	}
	if strings.Contains(code, "Warnings") {
		t.Errorf("the warning the hosted Configure already prints survived:\n%s", code)
	}
	if len(warned.unsupported) != 1 || !strings.Contains(warned.unsupported[0], "shared.Workdir") {
		t.Errorf("unsupported = %q, want the shared.Workdir a native package cannot import", warned.unsupported)
	}
	for _, name := range []string{"odd", "missing"} {
		if _, err := pkg.linter(name); err == nil {
			t.Errorf("%s: a linter the tool cannot read was accepted", name)
		}
	}
}

const upstreamAnalyzer = `// Package analyzer finds things.
//
// It has a long story.
package analyzer

import (
	"flag"
	"regexp"

	"example.org/flagged/internal/deep"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/internal/typesinternal"
)

var word = regexp.MustCompile("[a-z]+") // the word

// New builds the analyzer.
func New() *analysis.Analyzer {
	a := &analysis.Analyzer{Name: "flagged", Doc: "finds things", Run: run}
	a.Flags.Init("flagged", flag.ContinueOnError)
	return a
}

func init() { _ = deep.Depth }

func run(pass *analysis.Pass) (any, error) {
	// report every word
	_ = word.MatchString(pass.Pkg.Name()) && typesinternal.Imports(pass.Pkg, "fmt")
	return nil, nil
}
`

const upstreamTest = `package analyzer_test

import (
	"testing"

	"example.org/flagged/pkg/analyzer"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), analyzer.New(), "a", "strict")
	own := &analysis.Analyzer{Name: "own"}
	analysistest.Run(t, analysistest.TestData(), own, "wrapped")
}
`

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, src := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, elem ...string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func fakeRepository(t *testing.T) (root, module string) {
	t.Helper()
	root, module = t.TempDir(), t.TempDir()
	write(t, root, map[string]string{
		"go.work":                                  "go 1.27\n",
		"NOTICE":                                   "vxc\n",
		"changes/README.md":                        "fragments\n",
		"lint/host/host.go":                        hostSource,
		"lint/host/globalflags.go":                 hostFlags,
		"lint/coverage/golangci.json":              "{\"linters\": [\n  {\n   \"name\": \"other\",\n   \"status\": \"hosted\"\n  },\n  {\n   \"name\": \"flagged\",\n   \"module\": \"example.org/flagged\",\n   \"version\": \"v1.2.3\",\n   \"license\": \"MIT\",\n   \"status\": \"hosted\"\n  }\n]}\n",
		"lint/typed/native/native.go":              "package native\n\nimport (\n\t\"golang.org/x/tools/go/analysis\"\n\n\t\"" + vxcNative + "errcheck\"\n\t\"" + vxcNative + "unparam\"\n)\n\nvar Checks = []*analysis.Analyzer{\n\tunparam.Analyzer,\n}\n\nvar Linters = []Linter{\n\t{Analyzer: errcheck.Analyzer, Configure: errcheck.Configure},\n}\n",
		"lint/typed/internal/oracletest/oracle.go": "package oracletest\n\nvar FlagsetVariants = []Variant{\n\t{\"old\", nil},\n}\n\nvar FlagsetChecks = map[string]bool{\"old\": true}\n",
		"lint/typed/native/internal/xtools/typesinternal/types.go": "package typesinternal\n",
	})
	write(t, module, map[string]string{
		"go.mod":                                  "module example.org/flagged\n\ngo 1.22.3\n",
		"LICENSE":                                 "MIT License\n\nCopyright (c) 2024 A Person\n",
		"internal/deep/deep.go":                   "package deep\n\n// Depth is deep.\nconst Depth = 1\n",
		"pkg/analyzer/analyzer.go":                upstreamAnalyzer,
		"pkg/analyzer/analyzer_test.go":           upstreamTest,
		"pkg/analyzer/testdata/src/a/a.go":        "package a\n\nimport \"b\"\n\nvar x = b.X // want \"word\" `again`\n",
		"pkg/analyzer/testdata/src/b/b.go":        "package b\n\nvar X = 1\n",
		"pkg/analyzer/testdata/src/strict/s.go":   "package strict\n\nvar x = 1 // want \"strict word\"\n",
		"pkg/analyzer/testdata/src/wrapped/w.go":  "package wrapped\n\nvar x = 1 // want \"own\"\n",
		"pkg/analyzer/testdata/src/unused/u.go":   "package unused\n",
		"pkg/analyzer/testdata/src/skipped/sk.go": "package skipped\n\nvar x = 1 // want \"never\"\n",
	})
	return root, module
}

func TestAPortIsGeneratedFromTheNameOfAHostedLinter(t *testing.T) {
	root, module := fakeRepository(t)
	var out, errs bytes.Buffer
	code := run([]string{"-root", root, "-upstream", filepath.Join(module, "pkg", "analyzer"), "-module-dir", module, "-generate-only", "-issue", "7",
		"-variant", `strict=strict={"deep":true}`, "-skip", "skipped", "flagged"}, &out, &errs)
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errs.String())
	}
	native := filepath.Join(root, "lint", "typed", "native")
	code0 := read(t, native, "flagged", "analyzer.go")
	for _, want := range []string{
		"// Package flagged is the flagged linter of example.org/flagged v1.2.3, owned by vxc:", "package flagged\n",
		"\"" + vxcNative + "flagged/internal/deep\"", "\"" + vxcNative + "internal/xtools/typesinternal\"",
		"var word = sync.OnceValue(func() *regexp.Regexp {", "word().MatchString(", "// New builds the analyzer.\nfunc New()", "func setup() bool {", "var _ = setup()",
	} {
		if !strings.Contains(code0, want) {
			t.Errorf("no %q in analyzer.go:\n%s", want, code0)
		}
	}
	for _, gone := range []string{"long story", "the word", "report every word", "func init()"} {
		if strings.Contains(code0, gone) {
			t.Errorf("%q survived in analyzer.go", gone)
		}
	}
	vxc := read(t, native, "flagged", "vxc.go")
	for _, want := range []string{"var Analyzer = defaults()", "typedapi.DecodeSettings[typedapi.FlaggedSettings](\"flagged\", m)", "fmt.Errorf(\"flagged settings: %w\", err)", "func or(b *bool, def bool) bool", "a := New()"} {
		if !strings.Contains(vxc, want) {
			t.Errorf("no %q in vxc.go:\n%s", want, vxc)
		}
	}
	test := read(t, native, "flagged", "analyzer_test.go")
	if !strings.Contains(test, "package flagged_test") || !strings.Contains(test, "analyzer \""+vxcNative+"flagged\"") {
		t.Errorf("the upstream test does not import the port under the old package name:\n%s", test)
	}
	if got := read(t, native, "flagged", "internal", "deep", "deep.go"); !strings.Contains(got, "// Package deep is internal/deep of flagged, owned by vxc.\npackage deep") || !strings.Contains(got, "// Depth is deep.\nconst Depth = 1") {
		t.Errorf("internal/deep:\n%s", got)
	}
	if got := read(t, native, "flagged", "LICENSE"); !strings.Contains(got, "A Person") {
		t.Errorf("LICENSE:\n%s", got)
	}
	if got := read(t, native, "flagged", "testdata", "src", "a", "a.go"); !strings.Contains(got, "// want \"word\"") {
		t.Errorf("the test data of the port lost its want notes:\n%s", got)
	}
	fixtures := filepath.Join(native, "testdata", "upstream", "flagged")
	if got := read(t, fixtures, "go1.22", "a", "a.go"); !strings.Contains(got, "import \"example.com/b\"") || !strings.Contains(got, "//@ diag(re`word`), diag(re`again`)") {
		t.Errorf("fixture a:\n%s", got)
	}
	read(t, fixtures, "go1.22", "b", "b.go")
	if got := read(t, fixtures, "strict", "go1.22", "strict", "s.go"); !strings.Contains(got, "//@ diag(re`strict word`)") {
		t.Errorf("fixture strict:\n%s", got)
	}
	for _, absent := range []string{"go1.22/strict", "go1.22/wrapped", "go1.22/unused", "go1.22/skipped"} {
		if _, err := os.Stat(filepath.Join(fixtures, filepath.FromSlash(absent))); err == nil {
			t.Errorf("fixture %s was written", absent)
		}
	}
	reg := read(t, native, "native.go")
	if !strings.Contains(reg, "errcheck\"\n\t\""+vxcNative+"flagged\"\n\t\""+vxcNative+"unparam\"") || !strings.Contains(reg, "\t{Analyzer: errcheck.Analyzer, Configure: errcheck.Configure},\n\t{Analyzer: flagged.Analyzer, Configure: flagged.Configure},\n}") {
		t.Errorf("native.go:\n%s", reg)
	}
	oracle := read(t, root, "lint", "typed", "internal", "oracletest", "oracle.go")
	if !strings.Contains(oracle, "{\"strict\", map[string]map[string]any{\"flagged\": {\"deep\": true}}},\n}") || strings.Contains(oracle, "\"flagged\": true") {
		t.Errorf("oracle.go:\n%s", oracle)
	}
	inv := read(t, root, "lint", "coverage", "golangci.json")
	if !strings.Contains(inv, "\"name\": \"other\",\n   \"status\": \"hosted\"") || !strings.Contains(inv, "\"license\": \"MIT\",\n   \"status\": \"native\"") {
		t.Errorf("golangci.json:\n%s", inv)
	}
	if got := read(t, root, "NOTICE"); !strings.Contains(got, "vxc\nlint/typed/native/flagged/ is the flagged linter of example.org/flagged v1.2.3 (https://example.org/flagged), MIT,\nCopyright (c) 2024 A Person, and") {
		t.Errorf("NOTICE:\n%s", got)
	}
	if got := read(t, root, "changes", "7-native-flagged.md"); !strings.HasPrefix(got, "---\nsection: Changed\n---\n\n## en\n\n- `flagged` runs") || !strings.Contains(got, "\n## pt-br\n\n- `flagged` roda") {
		t.Errorf("fragment:\n%s", got)
	}
	for _, name := range []string{"analyzer.go", "analyzer_test.go", "vxc.go", filepath.Join("internal", "deep", "deep.go")} {
		src := read(t, native, "flagged", name)
		if _, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution); err != nil {
			t.Errorf("%s does not parse: %v", name, err)
		}
		if formatted, err := format.Source([]byte(src)); err != nil || string(formatted) != src {
			t.Errorf("%s is not gofmt-formatted (%v):\n%s", name, err, src)
		}
	}
	for _, want := range []string{"the upstream test runs wrapped with an analyzer of its own", "func init became setup", "package variable word became a sync.OnceValue", "flagged: 0 left for a person"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in the report:\n%s", want, out.String())
		}
	}
}

func TestAPortedOrUnknownLinterIsRefused(t *testing.T) {
	root, module := fakeRepository(t)
	args := []string{"-root", root, "-upstream", filepath.Join(module, "pkg", "analyzer"), "-module-dir", module, "-generate-only"}
	var out, errs bytes.Buffer
	if code := run(append(args, "nope"), &out, &errs); code != 1 || !strings.Contains(errs.String(), `no linter "nope"`) {
		t.Errorf("unknown linter: exit %d, %s", code, errs.String())
	}
	if code := run(append(args, "flagged"), &out, &errs); code != 0 {
		t.Fatalf("first run: exit %d, %s", code, errs.String())
	}
	errs.Reset()
	if code := run(append(args, "flagged"), &out, &errs); code != 1 || !strings.Contains(errs.String(), "not hosted") {
		t.Errorf("second run: exit %d, %s", code, errs.String())
	}
	if code := run([]string{"-root", root}, &out, &errs); code != 2 {
		t.Errorf("no name: exit %d", code)
	}
}

func TestAnUpstreamInternalPackageStaysImportableByThePort(t *testing.T) {
	for rel, want := range map[string]string{"internal": "core", "internal/deep": "deep", "pkg/analyzer/internal/mapping": "pkg/analyzer/mapping", "pkg/config": "pkg/config"} {
		if got := inner(rel); got != want {
			t.Errorf("inner(%q) = %q, want %q", rel, got, want)
		}
	}
}

func TestNewFilesAreKnownToGitBeforeTheReportCountsItsTests(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	write(t, root, map[string]string{"lint/typed/native/x/x_test.go": "package x\n", "changes/1-x.md": "x\n"})
	if out, err := command(root, nil, "git", "init", "-q"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, _ := command(root, nil, "git", "ls-files"); out != "" {
		t.Fatalf("git already lists %q", out)
	}
	if err := tracked(root, "lint/typed/native/x", "changes"); err != nil {
		t.Fatal(err)
	}
	out, err := command(root, nil, "git", "ls-files")
	if err != nil || !strings.Contains(out, "lint/typed/native/x/x_test.go") || !strings.Contains(out, "changes/1-x.md") {
		t.Fatalf("git ls-files = %q, %v", out, err)
	}
}
