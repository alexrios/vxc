package native_test

import (
	"errors"
	"flag"
	"fmt"
	"go/build"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/tools/staticcheck/config"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/native"
)

var update = flag.Bool("update", false, "record what the hosted analyzers report on the test data")

var onlyRules = flag.String("oracle.rules", "", "run the rule-parametrized tests for these rules only, a comma-separated list of registry names")

var ruleFilter = sync.OnceValues(func() (map[string]bool, error) {
	if *onlyRules == "" {
		return nil, nil
	}
	out := map[string]bool{}
	for _, n := range strings.Split(*onlyRules, ",") {
		n = strings.TrimSpace(n)
		if _, ok := typed.Registry[n]; !ok {
			return nil, fmt.Errorf("-oracle.rules names %q, which is no registered analyzer", n)
		}
		out[n] = true
	}
	return out, nil
})

func filtering(tb testing.TB) bool {
	tb.Helper()
	m, err := ruleFilter()
	if err != nil {
		tb.Fatal(err)
	}
	return m != nil
}

func selected(tb testing.TB, name string) bool {
	tb.Helper()
	m, err := ruleFilter()
	if err != nil {
		tb.Fatal(err)
	}
	return m == nil || m[name]
}

func selectedPairs(tb testing.TB, pairs []pair) []pair {
	tb.Helper()
	return slices.DeleteFunc(slices.Clone(pairs), func(p pair) bool { return !selected(tb, p.want.Name) })
}

// TestMain moves the user cache directory off the temporary one: staticcheck treats a file under it as Go build cache
// and reads no staticcheck.conf for it.
func TestMain(m *testing.M) {
	os.Exit(runPinned(m))
}

func runPinned(m *testing.M) int {
	cache, err := os.UserCacheDir()
	if err != nil || !strings.HasPrefix(os.TempDir(), cache) {
		return m.Run()
	}
	if os.Getenv("GOCACHE") == "" {
		if err := os.Setenv("GOCACHE", filepath.Join(cache, "go-build")); err != nil {
			panic(err)
		}
	}
	dir, err := os.MkdirTemp("", "vxc-cache-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if err := os.Setenv("XDG_CACHE_HOME", dir); err != nil {
		panic(err)
	}
	return m.Run()
}

var hosted = func() map[string]*analysis.Analyzer {
	m := map[string]*analysis.Analyzer{}
	for name, a := range typed.Registry {
		m[name] = a.Analyzer
	}
	return m
}()

type verdict struct {
	mu       sync.Mutex
	compared int
	facts    int
	hosted   []string
	diffs    []string
}

func (v *verdict) count(facts int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.facts += facts
}

func (v *verdict) add(hosted, diffs []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.compared += len(hosted)
	v.hosted = append(v.hosted, hosted...)
	v.diffs = append(v.diffs, diffs...)
}

func oracle(p pair, v *verdict) typed.Analyzer {
	want, got := p.want, p.got
	requires := slices.Clone(want.Requires)
	for _, r := range got.Requires {
		if !slices.Contains(requires, r) {
			requires = append(requires, r)
		}
	}
	return typed.Analyzer{Linter: typed.Registry[want.Name].Linter, Analyzer: &analysis.Analyzer{
		Name:     want.Name,
		Doc:      "the diagnostics of the hosted " + want.Name + ", compared with those of its port",
		Requires: requires,
		Run: func(pass *analysis.Pass) (any, error) {
			theirs, err := diagnose(pass, want)
			if err != nil {
				return nil, fmt.Errorf("hosted: %w", err)
			}
			ours, err := diagnose(pass, got)
			if err != nil {
				return nil, fmt.Errorf("native: %w", err)
			}
			a, b := rendered(pass.Fset, theirs), rendered(pass.Fset, ours)
			var diffs []string
			for _, d := range minus(a, b) {
				diffs = append(diffs, pass.Pkg.Path()+": only hosted: "+d)
			}
			for _, d := range minus(b, a) {
				diffs = append(diffs, pass.Pkg.Path()+": only native: "+d)
			}
			if p.facts != nil {
				theirs, ours := p.facts(pass)
				for _, d := range minus(theirs, ours) {
					diffs = append(diffs, pass.Pkg.Path()+": fact only hosted: "+d)
				}
				for _, d := range minus(ours, theirs) {
					diffs = append(diffs, pass.Pkg.Path()+": fact only native: "+d)
				}
				v.count(len(theirs))
			}
			v.add(a, diffs)
			for _, d := range theirs {
				pass.Report(d)
			}
			return nil, nil
		},
	}}
}

func diagnose(pass *analysis.Pass, a *analysis.Analyzer) ([]analysis.Diagnostic, error) {
	shadow := *pass
	shadow.Analyzer = a
	shadow.ResultOf = map[*analysis.Analyzer]any{}
	for _, r := range a.Requires {
		shadow.ResultOf[r] = pass.ResultOf[r]
	}
	var out []analysis.Diagnostic
	shadow.Report = func(d analysis.Diagnostic) { out = append(out, d) }
	_, err := a.Run(&shadow)
	return out, err
}

var goCache = sync.OnceValue(func() string {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out)) + string(filepath.Separator)
})

func rendered(fset *token.FileSet, ds []analysis.Diagnostic) []string {
	span := func(pos, end token.Pos) string {
		p := fset.PositionFor(pos, false)
		if c := goCache(); c != string(filepath.Separator) && strings.HasPrefix(p.Filename, c) {
			e := fset.PositionFor(end, true)
			return fmt.Sprintf("%s..%d:%d", fset.PositionFor(pos, true), e.Line, e.Column)
		}
		return fmt.Sprintf("%s..%d", p, fset.PositionFor(end, false).Offset)
	}
	out := make([]string, len(ds))
	for i, d := range ds {
		var b strings.Builder
		fmt.Fprintf(&b, "%s: %q category=%q url=%q", span(d.Pos, d.End), d.Message, d.Category, d.URL)
		for _, f := range d.SuggestedFixes {
			fmt.Fprintf(&b, " fix %q", f.Message)
			for _, e := range f.TextEdits {
				fmt.Fprintf(&b, " [%s -> %q]", span(e.Pos, e.End), e.NewText)
			}
		}
		for _, r := range d.Related {
			fmt.Fprintf(&b, " related %s %q", span(r.Pos, r.End), r.Message)
		}
		out[i] = b.String()
	}
	slices.Sort(out)
	return out
}

func minus(a, b []string) []string {
	var out []string
	for len(a) > 0 {
		switch {
		case len(b) == 0 || a[0] < b[0]:
			out, a = append(out, a[0]), a[1:]
		case a[0] == b[0]:
			a, b = a[1:], b[1:]
		default:
			b = b[1:]
		}
	}
	return out
}

func analyse(t *testing.T, dir string, loader typed.Loader, as []typed.Analyzer) (typed.Result, error) {
	t.Helper()
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: loader, Levers: typed.AllLevers()})
	if err != nil {
		return res, err
	}
	if len(res.Errors) > 0 {
		return res, fmt.Errorf("%s: %d errors, first: %w", dir, len(res.Errors), res.Errors[0])
	}
	return res, typeErrors(dir, res)
}

func typeErrors(dir string, res typed.Result) error {
	for _, f := range res.Findings {
		if f.Rule == "typecheck" {
			return fmt.Errorf("%s does not type-check, so its package was not compared: %s", dir, f)
		}
	}
	return nil
}

func run(t *testing.T, dir string, loader typed.Loader, as []typed.Analyzer) typed.Result {
	t.Helper()
	res, err := analyse(t, dir, loader, as)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

type fixture struct{ set, check, version, dir, flags string }

func fixtures(t *testing.T) []fixture {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join("testdata", "*", "*", "go*"))
	if err != nil {
		t.Fatal(err)
	}
	var out []fixture
	for _, d := range dirs {
		if !goVersion.MatchString(filepath.Base(d)) {
			continue
		}
		check := filepath.Dir(d)
		out = append(out, fixture{set: filepath.Base(filepath.Dir(check)), check: filepath.Base(check), version: filepath.Base(d), dir: d})
	}
	flagged, err := filepath.Glob(filepath.Join("testdata", "*", "*", "*", "go*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range flagged {
		if !goVersion.MatchString(filepath.Base(d)) {
			continue
		}
		flags := filepath.Dir(d)
		check := filepath.Dir(flags)
		out = append(out, fixture{set: filepath.Base(filepath.Dir(check)), check: filepath.Base(check), version: filepath.Base(d), dir: d, flags: filepath.Base(flags)})
	}
	return out
}

var goVersion = regexp.MustCompile(`^go[0-9.]+(-[a-z0-9]+)?$`)

func (f fixture) module(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(f.dir)); err != nil {
		t.Fatal(err)
	}
	unsimplified(t, dir)
	version, arch, _ := strings.Cut(strings.TrimPrefix(f.version, "go"), "-")
	mod := "module example.com\n\ngo " + version + "\n"
	if extra, err := os.ReadFile(filepath.Join(dir, "go.mod.extra")); err == nil {
		mod += "\n" + string(extra)
		if err := os.Remove(filepath.Join(dir, "go.mod.extra")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	if arch != "" {
		if err := os.WriteFile(filepath.Join(dir, archFile), []byte(arch), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const archFile = "GOARCH"

func target(tb testing.TB, dir string) (goos, goarch string) {
	tb.Helper()
	goos, goarch, _ = strings.Cut(recordedHost, "/")
	arch, err := os.ReadFile(filepath.Join(dir, archFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return goos, goarch
	case err != nil:
		tb.Fatal(err)
	}
	return goos, string(arch)
}

const keptUnsimplified = ".unsimplified"

func unsimplified(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go"+keptUnsimplified) {
			return err
		}
		return os.Rename(path, strings.TrimSuffix(path, keptUnsimplified))
	})
	if err != nil {
		t.Fatal(err)
	}
}

var (
	diagNote = regexp.MustCompile("diag\\s*\\((re)?(`[^`]*`|\"(?:[^\"\\\\]|\\\\.)*\")\\)")
	diagCall = regexp.MustCompile(`diag\s*\(`)
	wantNote = regexp.MustCompile("//\\s*want(?:\\s+\\+([0-9]+))?((?:\\s+(?:`[^`]*`|\"(?:[^\"\\\\]|\\\\.)*\"))+)\\s*$")
	wantPart = regexp.MustCompile("`[^`]*`|\"(?:[^\"\\\\]|\\\\.)*\"")
)

var ignoredExpectations = map[string]bool{"buildtag": true, "directive": true}
var analysisWant = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`")

type expectation struct {
	text    string
	pattern *regexp.Regexp
}

func (e expectation) matches(message string) bool {
	if e.pattern != nil {
		return e.pattern.MatchString(message)
	}
	return strings.Contains(message, e.text)
}

type line struct {
	file string
	n    int
}

func expectations(t *testing.T, dir, check string) map[line][]expectation {
	t.Helper()
	out := map[line][]expectation{}
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH = target(t, dir)
	if env, ok := platformBound[strings.ToUpper(check)]; ok && env[0] == "GOARCH" {
		ctx.GOARCH = env[1]
	}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		if built, err := ctx.MatchFile(filepath.Dir(path), filepath.Base(path)); err != nil || !built && !ignoredExpectations[check] {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, text := range strings.Split(string(src), "\n") {
			if m := wantNote.FindStringSubmatch(text); m != nil {
				n := i + 1
				if m[1] != "" {
					offset, err := strconv.Atoi(m[1])
					if err != nil {
						t.Fatalf("%s:%d: %s: %v", path, i+1, m[1], err)
					}
					n += offset
				}
				for _, part := range wantPart.FindAllString(m[2], -1) {
					text, err := strconv.Unquote(part)
					if err != nil {
						t.Fatalf("%s:%d: %s: %v", path, i+1, part, err)
					}
					out[line{path, n}] = append(out[line{path, n}], expectation{text: text, pattern: regexp.MustCompile(text)})
				}
				continue
			}
			if _, wants, ok := strings.Cut(text, "// want "); ok && !strings.Contains(text, "//@") {
				for _, w := range analysisWant.FindAllString(wants, -1) {
					pat, err := strconv.Unquote(w)
					if err != nil {
						t.Fatalf("%s:%d: %s: %v", path, i+1, w, err)
					}
					out[line{path, i + 1}] = append(out[line{path, i + 1}], expectation{text: pat, pattern: regexp.MustCompile(pat)})
				}
				continue
			}
			_, notes, found := strings.Cut(text, "//@")
			if !found {
				continue
			}
			ms := diagNote.FindAllStringSubmatch(notes, -1)
			if len(ms) != len(diagCall.FindAllString(notes, -1)) {
				t.Fatalf("%s:%d: an expectation this test cannot read: %s", path, i+1, notes)
			}
			for _, m := range ms {
				text, err := strconv.Unquote(m[2])
				if err != nil {
					t.Fatalf("%s:%d: %s: %v", path, i+1, m[2], err)
				}
				e := expectation{text: text}
				if m[1] != "" {
					e.pattern = regexp.MustCompile(text)
				}
				out[line{path, i + 1}] = append(out[line{path, i + 1}], e)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func annotated(t *testing.T, dir, check string, res typed.Result) {
	t.Helper()
	want := expectations(t, dir, check)
	for _, f := range res.Findings {
		if f.Rule != check || strings.HasPrefix(f.Message, check+"(related information): ") {
			continue
		}
		k := line{f.Pos.Filename, f.Pos.Line}
		i := slices.IndexFunc(want[k], func(e expectation) bool { return e.matches(f.Message) })
		if i < 0 {
			t.Errorf("%s: the test data of upstream expects no such diagnostic", f)
			continue
		}
		want[k] = slices.Delete(want[k], i, i+1)
	}
	for k, parts := range want {
		for _, p := range parts {
			t.Errorf("%s:%d: the test data of upstream expects a diagnostic matching %q", k.file, k.n, p.text)
		}
	}
}

type pair struct {
	want, got   *analysis.Analyzer
	facts       func(*analysis.Pass) (hosted, native []string)
	staticcheck *config.Config
}

func loader(tb testing.TB, dir string) typed.Loader {
	tb.Helper()
	return goList(tb, dir)
}

func goList(tb testing.TB, dir string) typed.GoList {
	tb.Helper()
	goos, goarch := target(tb, dir)
	env := append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch)
	_, err := os.Stat(filepath.Join(dir, "vendor"))
	switch {
	case err == nil:
		env = append(env, "GOFLAGS=-mod=vendor")
	case !errors.Is(err, fs.ErrNotExist):
		tb.Fatal(err)
	}
	return typed.GoList{Environ: env}
}

func ported() []pair {
	var out []pair
	for _, a := range native.Checks {
		out = append(out, pair{want: hosted[a.Name], got: a, facts: facts[a.Name]})
	}
	for _, l := range native.Linters {
		out = append(out, pair{want: hosted[l.Analyzer.Name], got: l.Analyzer, facts: facts[l.Analyzer.Name]})
	}
	return out
}

type variant struct {
	name     string
	settings map[string]map[string]any
}

var variants = []variant{
	{"check-exported", map[string]map[string]any{"unparam": {"check-exported": true}}},
	{"blank-asserts", map[string]map[string]any{"errcheck": {"check-blank": true, "check-type-assertions": true}}},
	{"blank-asserts-verbose", map[string]map[string]any{"errcheck": {"check-blank": true, "check-type-assertions": true, "verbose": true}}},
	{"no-default-exclusions", map[string]map[string]any{"errcheck": {"check-blank": true, "disable-default-exclusions": true}}},
	{"exclude-functions", map[string]map[string]any{"errcheck": {"check-blank": true, "exclude-functions": []any{"main.a", "(main.ErrorMakerInterface).MakeNilError", "custom_excludes.ErrorMakerInterface.MakeNilError", "(*os.File).Close", "os.Remove", "fmt.Fprintf(*bytes.Buffer)", "io.Copy(os.Stdout)"}}}},
	{"modernize-disable", map[string]map[string]any{"modernize": {"disable": []any{"any", "slicescontains", "nosuch"}}}},
	{"rowserrcheck-packages", map[string]map[string]any{"rowserrcheck": {"packages": []any{"example.com/rowserrcheckpkg/db", "github.com/jmoiron/sqlx"}}}},
	{"goconst-low", map[string]map[string]any{"goconst": {"min-len": 2, "min-occurrences": 2, "numbers": true, "min": 1, "max": 1000, "match-constant": true, "find-duplicates": true, "eval-const-expressions": true, "ignore-calls": false}}},
	{"cyclop-options", map[string]map[string]any{"cyclop": {"max-complexity": 3, "package-average": 5}}},
	{"protogetter-skip-any-generated", map[string]map[string]any{"protogetter": {"skip-any-generated": true}}},
	{"unqueryvet-options", map[string]map[string]any{"unqueryvet": {"check-n1": true, "check-sql-injection": true, "check-tx-leaks": true, "allowed-patterns": []any{`(?i)SELECT \* FROM audit\..*`}, "ignored-functions": []any{"Query"}}}},
	{"unqueryvet-no-sql-builders", map[string]map[string]any{"unqueryvet": {"check-sql-builders": false}}},
	{"unqueryvet-some-sql-builders", map[string]map[string]any{"unqueryvet": {"sql-builders": map[string]any{"squirrel": false, "gorm": false, "sqlx": false, "ent": false}}}},
	{"unqueryvet-other-sql-builders", map[string]map[string]any{"unqueryvet": {"sql-builders": map[string]any{"pgx": false, "bun": false, "sqlboiler": false, "jet": false}}}},
	{"unqueryvet-syntax", map[string]map[string]any{"unqueryvet": {"vxc-types-info": false, "check-sql-injection": true}}},
	{"maintidx-options", map[string]map[string]any{"maintidx": {"under": 100}}},
	{"varnamelen-options", map[string]map[string]any{"varnamelen": {"check-receiver": true, "check-return": true, "check-type-param": true, "ignore-names": []any{"err", "x"}, "ignore-decls": []any{"ok bool"}, "max-distance": 2, "min-name-length": 2, "ignore-type-assert-ok": true, "ignore-map-index-ok": true, "ignore-chan-recv-ok": true}}},
	{"testifylint-bool-compare", map[string]map[string]any{"testifylint": {"disable-all": true, "enable": []any{"bool-compare"}}}},
	{"unused-field-writes", map[string]map[string]any{"unused": {"field-writes-are-uses": false}}},
	{"unused-post-statements", map[string]map[string]any{"unused": {"post-statements-are-reads": true}}},
	{"unused-exported-fields", map[string]map[string]any{"unused": {"exported-fields-are-used": false}}},
	{"unused-parameters", map[string]map[string]any{"unused": {"parameters-are-used": false}}},
	{"unused-local-variables", map[string]map[string]any{"unused": {"local-variables-are-used": false}}},
	{"unused-generated", map[string]map[string]any{"unused": {"generated-is-used": false}}},
	{"unused-explicit-defaults", map[string]map[string]any{"unused": {"field-writes-are-uses": true, "post-statements-are-reads": false, "exported-fields-are-used": true, "parameters-are-used": true, "local-variables-are-used": true, "generated-is-used": true}}},
	{"unused-same-line", map[string]map[string]any{"unused": {"local-variables-are-used": false, "parameters-are-used": false}}},
	{"unused-all-flipped", map[string]map[string]any{"unused": {"field-writes-are-uses": false, "post-statements-are-reads": true, "exported-fields-are-used": false, "parameters-are-used": false, "local-variables-are-used": false, "generated-is-used": false}}},
}

var flagsetVariants = []variant{
	{"check-consumption", map[string]map[string]any{"bodyclose": {"check-consumption": true}}},
	{"always", map[string]map[string]any{"makezero": {"always": true}}},
	{"disableerrorchecks", map[string]map[string]any{"spancheck": {"checks": []any{"end", "record-error", "set-status"}, "ignore-check-signatures": []any{"telemetry.Record", "recordErr"}}}},
	{"enableall", map[string]map[string]any{"spancheck": {"checks": []any{"end", "record-error", "set-status"}, "extra-start-span-signatures": []any{"util.TestStartTrace:opentelemetry", "enableall.testStartTrace:opencensus"}}}},
	{"min-complexity-0", map[string]map[string]any{"gocognit": {"min-complexity": 0}}},
	{"min-complexity-3", map[string]map[string]any{"gocognit": {"min-complexity": 3}}},
	{"switch-mapliteral", map[string]map[string]any{"exhaustive": {"check": []any{"switch", "mapliteral"}}}},
	{"switch-mapliteral-enforce", map[string]map[string]any{"exhaustive": {"check": []any{"switch", "mapliteral"}, "explicit-exhaustive": true}}},
	{"switch-default", map[string]map[string]any{"exhaustive": {"check": []any{"switch"}, "default-signifies-exhaustive": true}}},
	{"switch-defrequire", map[string]map[string]any{"exhaustive": {"check": []any{"switch"}, "default-case-required": true}}},
	{"switch", map[string]map[string]any{"exhaustive": {"check": []any{"switch"}}}},
	{"switch-mapliteral-pattern", map[string]map[string]any{"exhaustive": {
		"check":            []any{"switch", "mapliteral"},
		"ignore-types":     []any{"t1", `^example.com/test/check/swtch/pattern\.P3$`, `^example.com/test/check/swtch/typ\.M1$`, `^example.com/test/check/swtch/pattern\.a2$`},
		"ignore-constants": []any{`^example.com/test/check/swtch/pattern\.x2+$`, `^example.com/test/check/swtch/pattern\.Y0$`, `^example.com/test/check/swtch/typnew\.Z3$`},
	}}},
	{"switch-mapliteral-includetype", map[string]map[string]any{"exhaustive": {
		"check":            []any{"switch", "mapliteral"},
		"only-types":       []any{"t1", `^example.com/test/check/swtch/pattern/includetype\.P3$`, `^example.com/test/check/swtch/typ\.M1$`, `^example.com/test/check/swtch/pattern/includetype\.a2$`},
		"ignore-constants": []any{`typ\.V0$`, `typ\.V4$`},
	}}},
	{"mapliteral-enforce", map[string]map[string]any{"exhaustive": {"check": []any{"mapliteral"}, "explicit-exhaustive": true}}},
	{"typeswitch", map[string]map[string]any{"exhaustive": {"check": []any{"typeswitch"}}}},
	{"typeswitch-default", map[string]map[string]any{"exhaustive": {"check": []any{"typeswitch"}, "default-signifies-exhaustive": true}}},
	{"typeswitch-pattern", map[string]map[string]any{"exhaustive": {
		"check":        []any{"typeswitch"},
		"ignore-types": []any{`^example.com/test/check/typeswitch/pattern\.i$`, `^example.com/test/check/typeswitch/pattern\.j$`, `^example.com/test/check/typeswitch/pattern\.a2$`},
	}}},
	{"typeswitch-gostd", map[string]map[string]any{"exhaustive": {"check": []any{"typeswitch"}}}},
	{"switch-typeswitch-doc", map[string]map[string]any{"exhaustive": {"check": []any{"switch", "typeswitch"}}}},
	{"multiline", map[string]map[string]any{"whitespace": {"multi-if": true, "multi-func": true}}},
	{"no_multiline", map[string]map[string]any{"whitespace": {"multi-if": false, "multi-func": false}}},
	{"funlen-lines", map[string]map[string]any{"funlen": {"lines": 1, "statements": 10}}},
	{"funlen-statements", map[string]map[string]any{"funlen": {"lines": 1, "statements": 1}}},
	{"funlen-inline", map[string]map[string]any{"funlen": {"lines": 1, "statements": 1}}},
	{"block-size-1", map[string]map[string]any{"nlreturn": {"block-size": 1}}},
	{"block-size-2", map[string]map[string]any{"nlreturn": {"block-size": 2}}},
	{"context-background", map[string]map[string]any{"usetesting": {"context-background": true}}},
	{"context-todo", map[string]map[string]any{"usetesting": {"context-todo": true}}},
	{"os-disabled-temp-dir", map[string]map[string]any{"usetesting": {"os-chdir": false, "os-mkdir-temp": false, "os-setenv": false, "os-create-temp": false, "os-temp-dir": true}}},
	{"t-begin", thelperOnly("test", "begin")},
	{"t-first", thelperOnly("test", "first")},
	{"t-name", thelperOnly("test", "name")},
	{"f-begin", thelperOnly("fuzz", "begin")},
	{"f-first", thelperOnly("fuzz", "first")},
	{"f-name", thelperOnly("fuzz", "name")},
	{"b-begin", thelperOnly("benchmark", "begin")},
	{"b-first", thelperOnly("benchmark", "first")},
	{"b-name", thelperOnly("benchmark", "name")},
	{"tb-begin", thelperOnly("tb", "begin")},
	{"tb-first", thelperOnly("tb", "first")},
	{"tb-name", thelperOnly("tb", "name")},
	{"exhaustruct-v5-test", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.Test`}})},
	{"exhaustruct-v5-aliases", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.(Base|Alias|Simple).*`}, "ignore-patterns": []any{`.*Excluded.*`}})},
	{"exhaustruct-v5-derived", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.(Base|Derived|External|Simple).*`}, "ignore-patterns": []any{`.*Excluded.*`}})},
	{"exhaustruct-v5-embedded", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.(Embedded|TestEmbedded|Simple).*`}})},
	{"exhaustruct-v5-generics", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.testGenericStruct`}})},
	{"exhaustruct-v5-anonymous", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.<anonymous>`}})},
	{"exhaustruct-v5-directives", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.(Test|Embedded|Simple|WithOptionalDirective).*`}, "ignore-patterns": []any{`.*Excluded.*`}})},
	{"exhaustruct-v5-optional-pattern", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*\.Test.*`}, "optional-patterns": []any{`.*\.TestOptionalByPattern`}, "explicit-mode": true})},
	{"exhaustruct-v5-explicit", exhaustructV5(map[string]any{"enforce-patterns": []any{`.*Enforced.*`}, "explicit-mode": true})},
	{"exhaustruct-v5-paren-tags", exhaustructV5(map[string]any{"ignore-patterns": []any{`.*\.ExcludedParen`}})},
	{"exhaustruct-v5-ignored-tags", exhaustructV5(map[string]any{"ignore-patterns": []any{`.*\.Excluded.*`, `.*\.<anonymous>`}})},
	{"exhaustruct-v5-allow-empty-returns", exhaustructV5(map[string]any{"allow-empty-returns": true})},
	{"exhaustruct-v5-allow-empty-declarations", exhaustructV5(map[string]any{"allow-empty-declarations": true})},
	{"exhaustruct-v5-allow-empty-blank-assignments", exhaustructV5(map[string]any{"allow-empty-blank-assignments": true})},
	{"exhaustruct-v5-allow-empty-patterns", exhaustructV5(map[string]any{"allow-empty-patterns": []any{".*Allowed.*", ".*Nested.*"}})},
}

func thelperOnly(group, check string) map[string]map[string]any {
	settings := map[string]any{}
	for _, g := range []string{"test", "fuzz", "benchmark", "tb"} {
		settings[g] = map[string]any{"begin": g == group && check == "begin", "first": g == group && check == "first", "name": g == group && check == "name"}
	}
	return map[string]map[string]any{"thelper": settings}
}

func exhaustructV5(s map[string]any) map[string]map[string]any {
	return map[string]map[string]any{"exhaustruct_v5": s}
}

var flagsetChecks = map[string]bool{"exhaustive": true, "bodyclose": true, "nlreturn": true, "whitespace": true, "gocognit": true, "funlen": true, "exhaustruct_v5": true}

var annotatedFlagsets = map[string]bool{"bodyclose": true, "makezero": true, "spancheck": true, "exhaustruct_v5": true}

var extraOwnChecks = map[string]bool{"arangolint": true}

func ownFlagset(own map[string]int, check string) bool {
	for k, v := range own {
		if v > 0 && strings.HasPrefix(k, check+".") {
			return true
		}
	}
	return false
}

func flagsetRuns(t *testing.T, name string) []variant {
	t.Helper()
	for _, v := range flagsetVariants {
		if v.name == name {
			return []variant{v}
		}
	}
	t.Fatalf("no flag set %q is ported to the oracle", name)
	return nil
}

var variantPairs = func() map[string][]pair {
	out := map[string][]pair{}
	for _, v := range append(slices.Clone(variants), flagsetVariants...) {
		as, err := typed.Select(slices.Sorted(maps.Keys(v.settings)))
		if err == nil {
			as, err = typed.Configure(as, v.settings)
		}
		if err != nil {
			panic(err)
		}
		for _, a := range as {
			if a.Native == nil {
				panic(fmt.Sprintf("the variant %s configures %s, which has no native analyzer", v.name, a.Name))
			}
			out[v.name] = append(out[v.name], pair{want: a.Analyzer, got: a.Native, facts: facts[a.Name]})
		}
	}
	return out
}()

func (v variant) pairs(t *testing.T) []pair {
	t.Helper()
	return variantPairs[v.name]
}

func oracles(pairs []pair) (map[string]*verdict, []typed.Analyzer) {
	verdicts := map[string]*verdict{}
	var as []typed.Analyzer
	for _, p := range pairs {
		verdicts[p.want.Name] = &verdict{}
		as = append(as, oracle(p, verdicts[p.want.Name]))
	}
	return verdicts, as
}

func compare(t *testing.T, dir string, loader typed.Loader, pairs []pair) (map[string]*verdict, typed.Result) {
	t.Helper()
	verdicts, as := oracles(pairs)
	if len(as) == 0 {
		return verdicts, typed.Result{}
	}
	var sc *config.Config
	for _, p := range pairs {
		if p.staticcheck != nil {
			sc = p.staticcheck
		}
	}
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: loader, Levers: typed.AllLevers(), Staticcheck: sc})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("%s: %d errors, first: %v", dir, len(res.Errors), res.Errors[0])
	}
	if err := typeErrors(dir, res); err != nil {
		t.Fatal(err)
	}
	return verdicts, res
}

var (
	anyTempModule = regexp.MustCompile(`(?:/[^/\s"]+)*/Test[^/\s"]*/\d{3}/`)
	anyGoBuild    = regexp.MustCompile(`(?:/[^/\s"]+)*/go-build/`)
	cgoFile       = regexp.MustCompile(`go-build/[0-9a-f]{2}/[0-9a-f]{64}-d\b`)
	cgoPrefix     = regexp.MustCompile(`_cgo_[0-9a-f]{12}_`)
)

var userDirs = sync.OnceValue(func() *strings.Replacer {
	type dir struct{ name, path string }
	var dirs []dir
	for _, d := range []struct {
		name string
		get  func() (string, error)
	}{
		{"$TMPDIR", func() (string, error) { return os.TempDir(), nil }},
		{"$CACHE", os.UserCacheDir},
		{"$CONFIG", os.UserConfigDir},
		{"$HOME", os.UserHomeDir},
	} {
		if p, err := d.get(); err == nil && p != "" {
			dirs = append(dirs, dir{d.name, p})
		}
	}
	slices.SortStableFunc(dirs, func(a, b dir) int { return len(b.path) - len(a.path) })
	var pairs []string
	for _, d := range dirs {
		pairs = append(pairs, "directory, for example "+d.path+`"`, "directory, for example "+d.name+`"`)
	}
	return strings.NewReplacer(pairs...)
})

func machineIndependent(s, dir string) string {
	return withoutCache(s, dir, goCache())
}

func withoutCache(s, dir, cache string) string {
	s = strings.ReplaceAll(s, dir+string(filepath.Separator), "")
	if cache != string(filepath.Separator) {
		s = strings.ReplaceAll(s, cache, "go-build/")
	}
	s = userDirs().Replace(anyGoBuild.ReplaceAllString(anyTempModule.ReplaceAllString(s, ""), "go-build/"))
	return cgoPrefix.ReplaceAllString(cgoFile.ReplaceAllString(s, "go-build/cgo-d"), "_cgo_X_")
}

func (f fixture) compare(t *testing.T, pairs []pair) map[string]*verdict {
	t.Helper()
	return f.compareAs(t, pairs, f.set == "upstream")
}

func (f fixture) compareAs(t *testing.T, pairs []pair, annotate bool) map[string]*verdict {
	t.Helper()
	dir := f.module(t)
	verdicts, res := compare(t, dir, f.loader(t, dir), pairs)
	if annotate && slices.ContainsFunc(pairs, func(p pair) bool {
		return p.want == hosted[f.check] || f.flags != "" && annotatedFlagsets[f.check] && p.want.Name == f.check
	}) {
		annotated(t, dir, f.check, res)
	}
	for _, v := range verdicts {
		for _, list := range [][]string{v.hosted, v.diffs} {
			for i := range list {
				list[i] = machineIndependent(list[i], dir)
			}
		}
	}
	return verdicts
}

const noDiagnostics = ".no-diagnostics"

func (f fixture) uncompared(verdicts map[string]*verdict) error {
	v, ok := verdicts[f.check]
	if !ok {
		if hosted[f.check] == nil {
			return nil
		}
		return fmt.Errorf("%s: the oracle runs no pair for %s here", f.dir, f.check)
	}
	if v.compared > 0 {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(f.dir, noDiagnostics))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %s compared zero diagnostics; fix the fixture, or record why it has none in %s", f.dir, f.check, filepath.Join(f.dir, noDiagnostics))
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(b)) == "" {
		return fmt.Errorf("%s: %s is empty; it must say why the fixture compares no diagnostics", filepath.Join(f.dir, noDiagnostics), noDiagnostics)
	}
	return nil
}

var unowned = map[string]bool{"config": true}

func (f fixture) owner(t *testing.T) string {
	t.Helper()
	if unowned[f.check] {
		return ""
	}
	if hosted[f.check] == nil {
		t.Fatalf("the fixture %s is named after no registered analyzer, so no rule owns it", f.dir)
	}
	return f.check
}

func (f fixture) selected(t *testing.T) bool {
	t.Helper()
	return unowned[f.check] || selected(t, f.check)
}

func (f fixture) recorded(t *testing.T, label string, verdicts map[string]*verdict) {
	t.Helper()
	f.record(t, label, verdicts, f.owner(t))
}

func (f fixture) recordedAll(t *testing.T, label string, verdicts map[string]*verdict) {
	t.Helper()
	f.record(t, label, verdicts, "")
}

func ruleOf(line string) string {
	rule, _, _ := strings.Cut(line, " ")
	return rule
}

func recordLines(data []byte) []string {
	if s := strings.TrimSuffix(string(data), "\n"); s != "" {
		return strings.Split(s, "\n")
	}
	return nil
}

func (f fixture) record(t *testing.T, label string, verdicts map[string]*verdict, owner string) {
	t.Helper()
	kept := func(rule string) bool { return owner == "" || rule == owner }
	var lines []string
	for name, v := range verdicts {
		if !kept(name) || !selected(t, name) {
			continue
		}
		for _, d := range v.hosted {
			lines = append(lines, name+" "+d)
		}
	}
	slices.Sort(lines)
	path := filepath.Join("testdata", "recorded", f.set, f.check, f.version+label+".txt")
	want, err := os.ReadFile(path)
	if *update {
		if err == nil && filtering(t) {
			for _, l := range recordLines(want) {
				if kept(ruleOf(l)) && !selected(t, ruleOf(l)) {
					lines = append(lines, l)
				}
			}
			slices.Sort(lines)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err != nil {
		t.Fatalf("no record of what the hosted analyzers report here; run the test with -update: %v", err)
	}
	if filtering(t) {
		want = []byte(strings.Join(slices.DeleteFunc(recordLines(want), func(l string) bool { return !selected(t, ruleOf(l)) }), "\n") + "\n")
	}
	if got := strings.Join(lines, "\n") + "\n"; string(want) != got {
		recorded := recordLines(want)
		t.Errorf("the hosted analyzers no longer report what %s records (run with -update after reading the difference)\nonly recorded: %q\nonly reported: %q", path, minus(recorded, lines), minus(lines, recorded))
	}
}

func TestPortedChecksMatchTheHostedOnesOnTestDataPart1of4(t *testing.T) { portedChecksMatch(t, 0) }
func TestPortedChecksMatchTheHostedOnesOnTestDataPart2of4(t *testing.T) { portedChecksMatch(t, 1) }
func TestPortedChecksMatchTheHostedOnesOnTestDataPart3of4(t *testing.T) { portedChecksMatch(t, 2) }
func TestPortedChecksMatchTheHostedOnesOnTestDataPart4of4(t *testing.T) { portedChecksMatch(t, 3) }

func portedChecksMatch(t *testing.T, part int) {
	t.Helper()
	t.Parallel()
	assign := checkParts(fixtures(t), oracleParts)
	var mu sync.Mutex
	own := map[string]int{}
	var cov coverage
	runs := []variant{{name: "", settings: nil}}
	runs = append(runs, variants...)
	t.Run("fixtures", func(t *testing.T) {
		t.Parallel()
		cov.list()
		for _, f := range fixtures(t) {
			if !f.selected(t) || assign[f.check] != part {
				continue
			}
			fixtureRuns := runs
			if f.flags != "" {
				fixtureRuns = flagsetRuns(t, f.flags)
			}
			for _, r := range fixtureRuns {
				if r.settings != nil && r.settings[f.check] == nil {
					continue
				}
				cov.plan(f.check)
				t.Run(filepath.Join(f.set, f.check, f.version, r.name), func(t *testing.T) {
					cov.start(f.check)
					pairs, label := ported(), ""
					t.Parallel()
					if hostBound[f.check] && runtime.GOOS+"/"+runtime.GOARCH != recordedHost {
						t.Skipf("%s reads the GOOS and GOARCH of the process, and its record holds for %s only", f.check, recordedHost)
					}
					if r.settings != nil {
						pairs, label = r.pairs(t), "."+r.name
					}
					pairs = selectedPairs(t, pairs)
					compared := 0
					verdicts := f.compare(t, pairs)
					f.recorded(t, label, verdicts)
					for name, v := range verdicts {
						for _, d := range v.diffs {
							t.Errorf("%s: %s", name, d)
						}
						compared += v.compared
						if name == f.check && (f.set == "upstream" || f.set == "extra" && extraOwnChecks[name]) {
							mu.Lock()
							own[name+label] += v.compared
							mu.Unlock()
						}
					}
					if err := f.uncompared(verdicts); err != nil {
						t.Error(err)
					}
					t.Logf("%d diagnostics compared", compared)
				})
			}
		}
	})
	t.Cleanup(func() {
		var partial []string
		defer func() {
			if len(partial) > 0 {
				t.Logf("only some fixtures of %s ran in this process, so the check that their own test data compared a diagnostic is judged where all of a check ran", strings.Join(partial, ", "))
			}
		}()
		names := typed.Ported()
		for _, r := range append(slices.Clone(variants), flagsetVariants...) {
			for n := range r.settings {
				names = append(names, n+"."+r.name)
			}
		}
		for _, n := range names {
			base, _, _ := strings.Cut(n, ".")
			if !selected(t, base) || assign[base] != part {
				continue
			}
			if !cov.whole(base) {
				partial = append(partial, n)
				continue
			}
			if own[n] == 0 && (!flagsetChecks[n] || !ownFlagset(own, n)) && (!hostBound[n] || onRecordedHost()) {
				t.Errorf("the hosted %s reported nothing on its own test data of upstream under testdata/upstream: nothing was compared", n)
			}
			t.Logf("%s: %d diagnostics compared on its own upstream test data", n, own[n])
		}
	})
}

func intercept(a *analysis.Analyzer, mutate func([]analysis.Diagnostic) []analysis.Diagnostic) *analysis.Analyzer {
	m := &analysis.Analyzer{Name: a.Name, Doc: a.Doc, Requires: a.Requires}
	m.Run = func(pass *analysis.Pass) (any, error) {
		ds, err := diagnose(pass, a)
		for _, d := range mutate(ds) {
			pass.Report(d)
		}
		return nil, err
	}
	return m
}

func each(change func(*analysis.Diagnostic)) func([]analysis.Diagnostic) []analysis.Diagnostic {
	return func(ds []analysis.Diagnostic) []analysis.Diagnostic {
		out := slices.Clone(ds)
		if len(out) > 0 {
			change(&out[0])
		}
		return out
	}
}

func TestTheOracleCatchesAWrongCheck(t *testing.T) {
	t.Parallel()
	wrong := []struct {
		name, check string
		mutate      func([]analysis.Diagnostic) []analysis.Diagnostic
		caught      bool
	}{
		{"an identical check", "S1038", func(ds []analysis.Diagnostic) []analysis.Diagnostic { return ds }, false},
		{"a lost finding", "S1038", func(ds []analysis.Diagnostic) []analysis.Diagnostic { return ds[min(1, len(ds)):] }, true},
		{"an extra finding", "S1038", func(ds []analysis.Diagnostic) []analysis.Diagnostic { return append(ds, ds[:min(1, len(ds))]...) }, true},
		{"a changed message", "S1038", each(func(d *analysis.Diagnostic) { d.Message += "." }), true},
		{"a position one column off", "S1038", each(func(d *analysis.Diagnostic) { d.Pos++ }), true},
		{"an end one column off", "S1038", each(func(d *analysis.Diagnostic) { d.End-- }), true},
		{"a lost fix", "QF1010", each(func(d *analysis.Diagnostic) { d.SuggestedFixes = nil }), true},
		{"a changed fix", "QF1010", each(func(d *analysis.Diagnostic) {
			fix := d.SuggestedFixes[0]
			fix.TextEdits = []analysis.TextEdit{{Pos: fix.TextEdits[0].Pos, End: fix.TextEdits[0].End, NewText: []byte("string(x)")}}
			d.SuggestedFixes = []analysis.SuggestedFix{fix}
		}), true},
	}
	for _, w := range wrong {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			if !selected(t, w.check) {
				t.Logf("-oracle.rules leaves %s out", w.check)
				return
			}
			f := fixture{set: "upstream", check: w.check, version: "go1.0", dir: filepath.Join("testdata", "upstream", w.check, "go1.0")}
			v := f.compare(t, []pair{{want: hosted[w.check], got: intercept(hosted[w.check], w.mutate)}})[w.check]
			if v.compared == 0 {
				t.Fatal("nothing was compared")
			}
			if caught := len(v.diffs) > 0; caught != w.caught {
				t.Fatalf("the oracle reported %d differences over %d diagnostics; caught = %v, want %v", len(v.diffs), v.compared, caught, w.caught)
			}
			t.Logf("%d diagnostics compared, %d differences, first: %.160s", v.compared, len(v.diffs), strings.Join(v.diffs[:min(1, len(v.diffs))], ""))
		})
	}
}

func TestTheOracleRefusesAFixtureThatCompilesNothing(t *testing.T) {
	t.Parallel()
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "go.mod"), []byte("module example.com/broken\n\ngo 1.18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "a.go"), []byte("package a\n\nvar x int = \"not an int\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	as := []typed.Analyzer{oracle(pair{want: hosted["SA4000"], got: hosted["SA4000"]}, &verdict{})}
	res, err := typed.Run(t.Context(), typed.Options{Dir: broken, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.GoList{}, Levers: typed.AllLevers()})
	if err != nil {
		t.Fatal(err)
	}
	if typeErrors(broken, res) == nil {
		t.Fatal("a package that does not type-check passed the oracle")
	}

	f := fixture{set: "upstream", check: "SA4000", version: "go1.18", dir: t.TempDir()}
	if err := f.uncompared(map[string]*verdict{"SA4000": {}}); err == nil {
		t.Fatal("a fixture that compares zero diagnostics passed without an opt-out")
	}
	if err := os.WriteFile(filepath.Join(f.dir, noDiagnostics), []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.uncompared(map[string]*verdict{"SA4000": {}}); err == nil {
		t.Fatal("an opt-out without a reason passed")
	}
	if err := os.WriteFile(filepath.Join(f.dir, noDiagnostics), []byte("clean: no duplicated values to report\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.uncompared(map[string]*verdict{"SA4000": {}}); err != nil {
		t.Fatalf("an opt-out with a reason was refused: %v", err)
	}
	if err := f.uncompared(map[string]*verdict{"SA4000": {compared: 1}}); err != nil {
		t.Fatalf("a fixture that compared diagnostics was refused: %v", err)
	}
}

var platformBound = map[string][2]string{"SA1027": {"GOARCH", "386"}}

func (f fixture) loader(tb testing.TB, dir string) typed.Loader {
	tb.Helper()
	g := goList(tb, dir)
	if env, ok := platformBound[strings.ToUpper(f.check)]; ok {
		g.Environ = append(g.Environ, env[0]+"="+env[1])
	}
	return g
}

func TestRecordedPositionsDoNotDependOnTheBuildCacheName(t *testing.T) {
	const line = `ST1000 %s/60/60047a4d-d:5:1..5:12: "at least one file"`
	want := fmt.Sprintf(line, "go-build")
	for _, cache := range []string{"/home/user/.cache/go-build/", "/work/gocache/", "/x/y/vxc-cache-123/"} {
		got := withoutCache(fmt.Sprintf(line, strings.TrimSuffix(cache, "/")), "/mod", cache)
		if got != want {
			t.Errorf("cache %q: got %q, want %q", cache, got, want)
		}
	}
}

func TestRecordedPositionsDoNotDependOnTheCgoBuild(t *testing.T) {
	const line = `unused %s:44:5..0:0: "var %sCfunc_add is unused"`
	want := fmt.Sprintf(line, "go-build/cgo-d", "_cgo_X_")
	for _, build := range []struct{ file, prefix string }{
		{"go-build/89/898786416e1c96b74ec1116e37aa6b166afae889007e02a92b4abc343b32bc9c-d", "_cgo_83840d5da9b9_"},
		{"/home/user/.cache/go-build/51/51e1aa0c7c3f3d6a1c1e7c1b0b1a0f4e5d6c7b8a9f0e1d2c3b4a5968778695a4-d", "_cgo_0123456789ab_"},
	} {
		got := withoutCache(fmt.Sprintf(line, build.file, build.prefix), "/mod", "/home/user/.cache/go-build/")
		if got != want {
			t.Errorf("%s: got %q, want %q", build.file, got, want)
		}
	}
	if got := withoutCache(`ST1000 go-build/60/60047a4d-d:5:1..5:12: "_cgo_short_"`, "/mod", "/c/"); got != `ST1000 go-build/60/60047a4d-d:5:1..5:12: "_cgo_short_"` {
		t.Errorf("a name that is no cgo build file changed: %q", got)
	}
}
