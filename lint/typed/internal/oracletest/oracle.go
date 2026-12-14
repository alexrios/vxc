// Package oracletest is the oracle the native test packages share: it runs a ported check next to its hosted
// analyzer on the test data of lint/typed/native and reports every diagnostic and fact on which they differ.
package oracletest

import (
	"errors"
	"flag"
	"fmt"
	"go/build"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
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

// Updating reports whether the run was asked with -update to record what the hosted analyzers report.
func Updating() bool {
	return *update
}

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

// Filtering reports whether -oracle.rules narrows the run to some rules.
func Filtering(tb testing.TB) bool {
	tb.Helper()
	m, err := ruleFilter()
	if err != nil {
		tb.Fatal(err)
	}
	return m != nil
}

// Selected reports whether -oracle.rules leaves the rule name in, which it does when the flag is unset.
func Selected(tb testing.TB, name string) bool {
	tb.Helper()
	m, err := ruleFilter()
	if err != nil {
		tb.Fatal(err)
	}
	return m == nil || m[name]
}

// SelectedPairs returns the pairs whose hosted analyzer -oracle.rules leaves in.
func SelectedPairs(tb testing.TB, pairs []Pair) []Pair {
	tb.Helper()
	return slices.DeleteFunc(slices.Clone(pairs), func(p Pair) bool { return !Selected(tb, p.Want.Name) })
}

// RunPinned parses the flags, exits with 2 on a bad -oracle.rules, and runs the tests with the user cache directory
// moved off the temporary one: staticcheck treats a file under it as Go build cache and reads no staticcheck.conf.
func RunPinned(m *testing.M) int {
	flag.Parse()
	if _, err := ruleFilter(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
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

var moduleRoot = sync.OnceValues(func() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the working directory, so the test data of lint/typed/native is out of reach")
		}
		dir = parent
	}
})

// Testdata returns the path of elem under lint/typed/native/testdata, found from the go.mod of the lint module above
// the working directory, so a test package at any depth of the module reads the same files.
func Testdata(elem ...string) string {
	root, err := moduleRoot()
	if err != nil {
		panic(err)
	}
	return filepath.Join(append([]string{root, "typed", "native", "testdata"}, elem...)...)
}

var hosted = func() map[string]*analysis.Analyzer {
	m := map[string]*analysis.Analyzer{}
	for name, a := range hostedRegistry {
		m[name] = a.Analyzer
	}
	return m
}()

// HostedAnalyzer returns the analyzer the oracle compares the port of the named check with, or nil.
func HostedAnalyzer(name string) *analysis.Analyzer {
	return hosted[name]
}

// Verdict is what the oracle saw for one check: the diagnostics and facts compared, the hosted diagnostics and the
// differences.
type Verdict struct {
	mu       sync.Mutex
	Compared int
	Facts    int
	Hosted   []string
	Diffs    []string
}

func (v *Verdict) count(facts int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.Facts += facts
}

func (v *Verdict) add(hosted, diffs []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.Compared += len(hosted)
	v.Hosted = append(v.Hosted, hosted...)
	v.Diffs = append(v.Diffs, diffs...)
}

func oracle(p Pair, v *Verdict) typed.Analyzer {
	want, got := p.Want, p.Got
	requires := slices.Clone(want.Requires)
	for _, r := range got.Requires {
		if !slices.Contains(requires, r) {
			requires = append(requires, r)
		}
	}
	linter := typed.Registry[want.Name].Linter
	var space *factSpace
	var factTypes []analysis.Fact
	if linter == "govet" && len(got.FactTypes) > 0 || want.Name == "contextcheck" || want.Name == "gochecksumtype" {
		space = newFactSpace()
		factTypes = slices.Clone(want.FactTypes)
	}
	return typed.Analyzer{Linter: linter, Analyzer: &analysis.Analyzer{
		Name:      want.Name,
		Doc:       "the diagnostics of the hosted " + want.Name + ", compared with those of its port",
		Requires:  requires,
		FactTypes: factTypes,
		Run: func(pass *analysis.Pass) (any, error) {
			theirs, err := diagnose(pass, want, nil)
			ours, nerr := diagnose(pass, got, space)
			if err != nil || nerr != nil {
				if err != nil && nerr != nil && fmt.Sprint(err) == fmt.Sprint(nerr) {
					v.add([]string{pass.Pkg.Path() + ": both analyzers fail: " + err.Error()}, nil)
					return nil, nil
				}
				v.add(nil, []string{fmt.Sprintf("%s: the hosted and the native analyzer fail differently: hosted %v, native %v", pass.Pkg.Path(), err, nerr)})
				return nil, nil
			}
			a, b := rendered(pass.Fset, theirs), rendered(pass.Fset, ours)
			var diffs []string
			for _, d := range minus(a, b) {
				diffs = append(diffs, pass.Pkg.Path()+": only hosted: "+d)
			}
			for _, d := range minus(b, a) {
				diffs = append(diffs, pass.Pkg.Path()+": only native: "+d)
			}
			if p.Facts != nil {
				theirs, ours := p.Facts(pass)
				for _, d := range minus(theirs, ours) {
					diffs = append(diffs, pass.Pkg.Path()+": fact only hosted: "+d)
				}
				for _, d := range minus(ours, theirs) {
					diffs = append(diffs, pass.Pkg.Path()+": fact only native: "+d)
				}
				v.count(len(theirs))
			} else if space != nil {
				theirs, ours := passFacts(pass), spaceFacts(space, pass)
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

// Diagnose runs the analyzer a on a copy of pass that hands it the results it requires and collects its diagnostics;
// a panic of the analyzer is returned as an error.
func Diagnose(pass *analysis.Pass, a *analysis.Analyzer) ([]analysis.Diagnostic, error) {
	return diagnose(pass, a, nil)
}

func diagnose(pass *analysis.Pass, a *analysis.Analyzer, space *factSpace) ([]analysis.Diagnostic, error) {
	shadow := *pass
	if space != nil {
		space.install(&shadow)
	}
	shadow.Analyzer = a
	shadow.ResultOf = map[*analysis.Analyzer]any{}
	for _, r := range a.Requires {
		shadow.ResultOf[r] = pass.ResultOf[r]
	}
	var out []analysis.Diagnostic
	shadow.Report = func(d analysis.Diagnostic) { out = append(out, d) }
	_, err := runRecovering(a, &shadow)
	return out, err
}

func runRecovering(a *analysis.Analyzer, pass *analysis.Pass) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return a.Run(pass)
}

var goRoot = sync.OnceValue(func() string {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
})

var goCache = sync.OnceValue(func() string {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out)) + string(filepath.Separator)
})

func passFacts(pass *analysis.Pass) []string {
	return factLines(pass.Fset, pass.Pkg, pass.AllObjectFacts(), pass.AllPackageFacts())
}

func spaceFacts(s *factSpace, pass *analysis.Pass) []string {
	objs, pkgs := s.of(pass.Pkg)
	return factLines(pass.Fset, pass.Pkg, objs, pkgs)
}

func factLines(fset *token.FileSet, pkg *types.Package, objs []analysis.ObjectFact, pkgs []analysis.PackageFact) []string {
	var out []string
	for _, f := range objs {
		if f.Object == nil || f.Object.Pkg() != pkg {
			continue
		}
		out = append(out, fmt.Sprintf("object %s.%s %s %s %s", f.Object.Pkg().Path(), f.Object.Name(), fset.Position(f.Object.Pos()), factType(f.Fact), f.Fact))
	}
	for _, f := range pkgs {
		if f.Package != pkg {
			continue
		}
		out = append(out, fmt.Sprintf("package %s %s %s", f.Package.Path(), factType(f.Fact), f.Fact))
	}
	slices.Sort(out)
	return out
}

func factType(f analysis.Fact) string {
	t := reflect.TypeOf(f)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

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

// Analyse runs the analyzers on every package under dir and fails on a load error or a package that does not
// type-check.
func Analyse(t *testing.T, dir string, loader typed.Loader, as []typed.Analyzer) (typed.Result, error) {
	t.Helper()
	return AnalyseWith(t, dir, loader, as, false)
}

// AnalyseWith is Analyse that, when brokenAllowed is set, lets a package that does not type-check through.
func AnalyseWith(t *testing.T, dir string, loader typed.Loader, as []typed.Analyzer, brokenAllowed bool) (typed.Result, error) {
	t.Helper()
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: loader, Levers: typed.AllLevers()})
	if err != nil {
		return res, err
	}
	if len(res.Errors) > 0 {
		return res, fmt.Errorf("%s: %d errors, first: %w", dir, len(res.Errors), res.Errors[0])
	}
	return res, typeErrors(dir, res, brokenAllowed)
}

func typeErrors(dir string, res typed.Result, brokenAllowed bool) error {
	for _, f := range res.Findings {
		if f.Rule == "typecheck" && !brokenAllowed {
			return fmt.Errorf("%s does not type-check, so its package was not compared: %s", dir, f)
		}
	}
	return nil
}

// Run is Analyse that fails the test on its error.
func Run(t *testing.T, dir string, loader typed.Loader, as []typed.Analyzer) typed.Result {
	t.Helper()
	return RunAllowing(t, dir, loader, as, false)
}

// RunAllowing is Run that, when illTyped is set, keeps a package that does not type-check.
func RunAllowing(t *testing.T, dir string, loader typed.Loader, as []typed.Analyzer, illTyped bool) typed.Result {
	t.Helper()
	res, err := AnalyseWith(t, dir, loader, as, illTyped)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// Fixture is one module of the test data: its set (upstream, extra), check, Go version, directory and, for a
// fixture of a flag set, the flag set's name.
type Fixture struct{ Set, Check, Version, Dir, Flags string }

// Fixtures lists every fixture of the test data, those of the flag sets included, and fails when there is none.
func Fixtures(t *testing.T) []Fixture {
	t.Helper()
	dirs, err := filepath.Glob(Testdata("*", "*", "go*"))
	if err != nil {
		t.Fatal(err)
	}
	var out []Fixture
	for _, d := range dirs {
		if !goVersion.MatchString(filepath.Base(d)) {
			continue
		}
		check := filepath.Dir(d)
		out = append(out, Fixture{Set: filepath.Base(filepath.Dir(check)), Check: filepath.Base(check), Version: filepath.Base(d), Dir: d})
	}
	flagged, err := filepath.Glob(Testdata("*", "*", "*", "go*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range flagged {
		if !goVersion.MatchString(filepath.Base(d)) {
			continue
		}
		flags := filepath.Dir(d)
		check := filepath.Dir(flags)
		out = append(out, Fixture{Set: filepath.Base(filepath.Dir(check)), Check: filepath.Base(check), Version: filepath.Base(d), Dir: d, Flags: filepath.Base(flags)})
	}
	if len(out) == 0 {
		t.Fatalf("no fixture under %s", Testdata())
	}
	return out
}

var goVersion = regexp.MustCompile(`^go[0-9.]+(-[a-z0-9]+)?$`)

// HasUpstream reports whether the check has test data of upstream under testdata/upstream.
func HasUpstream(check string) bool {
	_, err := os.Stat(Testdata("upstream", check))
	return err == nil
}

// Module copies the fixture into a temporary module and returns its directory; a fixture with no go.mod of its own
// gets the go.mod of its Go version.
func (f Fixture) Module(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(f.Dir)); err != nil {
		t.Fatal(err)
	}
	unsimplified(t, dir)
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return dir
	}
	version, arch, _ := strings.Cut(strings.TrimPrefix(f.Version, "go"), "-")
	mod := "module example.com\n\ngo " + version + "\n"
	if extra, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "go.mod.extra"))); err == nil {
		mod += "\n" + string(extra)
		if err := os.Remove(filepath.Join(dir, "go.mod.extra")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
		t.Fatal(err)
	}
	if arch != "" {
		if err := os.WriteFile(filepath.Join(dir, archFile), []byte(arch), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const archFile = "GOARCH"

func target(tb testing.TB, dir string) (goos, goarch string) {
	tb.Helper()
	goos, goarch, _ = strings.Cut(RecordedHost, "/")
	arch, err := os.ReadFile(filepath.Clean(filepath.Join(dir, archFile)))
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
	var kept []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go"+keptUnsimplified) {
			kept = append(kept, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range kept {
		if err := os.Rename(path, strings.TrimSuffix(path, keptUnsimplified)); err != nil {
			t.Fatal(err)
		}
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
	met     bool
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
	if env, ok := PlatformBound[strings.ToUpper(check)]; ok && env[0] == "GOARCH" {
		ctx.GOARCH = env[1]
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		if built, err := ctx.MatchFile(filepath.Dir(path), filepath.Base(path)); err != nil || !built && !ignoredExpectations[check] {
			return err
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		src, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatal(err)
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
	}
	return out
}

func annotatedWhere(t *testing.T, dir, check string, res typed.Result, keep func(message string) bool) {
	t.Helper()
	want := expectations(t, dir, check)
	for k, parts := range want {
		want[k] = slices.DeleteFunc(parts, func(e expectation) bool { return !keep(e.text) })
	}
	for _, f := range res.Findings {
		if f.Rule != check || strings.HasPrefix(f.Message, check+"(related information): ") || !keep(f.Message) {
			continue
		}
		msg := f.Message
		if check == "iface" {
			_, msg, _ = strings.Cut(msg, ": ")
		}
		k := line{f.Pos.Filename, f.Pos.Line}
		i := slices.IndexFunc(want[k], func(e expectation) bool { return !e.met && e.matches(msg) })
		if i < 0 {
			t.Errorf("%s: the test data of upstream expects no such diagnostic", f)
			continue
		}
		want[k][i].met = true
	}
	for k, parts := range want {
		for _, p := range parts {
			if !p.met {
				t.Errorf("%s:%d: the test data of upstream expects a diagnostic matching %q", k.file, k.n, p.text)
			}
		}
	}
}

// Pair is a hosted analyzer and its port, with the facts both give a package when the check compares facts, and the
// staticcheck configuration of a settings variant.
type Pair struct {
	Want, Got   *analysis.Analyzer
	Facts       func(*analysis.Pass) (hosted, native []string)
	Staticcheck *config.Config
}

// Loader lists the packages of the module in dir for the GOOS and GOARCH it records, from its vendor directory if any.
func Loader(tb testing.TB, dir string) typed.Loader {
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

func govetPair(name string, want, got *analysis.Analyzer) Pair {
	p := Pair{Want: want, Got: got, Facts: facts[name]}
	if govetGlobalFlags[name] && want != nil && got != nil {
		p.Want = guardGovetFlags(name, want, hostedRegistry[name].Configure, nil)
		p.Got = guardGovetFlags(name, got, typed.Registry[name].Configure, nil)
	}
	return p
}

// Ported pairs every native check and linter with the hosted analyzer of its name, under the default settings.
func Ported() []Pair {
	var out []Pair
	for _, a := range native.Checks {
		out = append(out, govetPair(a.Name, hosted[a.Name], a))
	}
	for _, l := range native.Linters {
		out = append(out, govetPair(l.Analyzer.Name, hosted[l.Analyzer.Name], l.Analyzer))
	}
	return out
}

// Variant is a named set of linter settings the oracle runs the configured analyzers under.
type Variant struct {
	Name     string
	Settings map[string]map[string]any
}

// Variants are the settings variants every fixture of a configured check runs under, besides the defaults.
var Variants = []Variant{
	{"check-exported", map[string]map[string]any{"unparam": {"check-exported": true}}},
	{"blank-asserts", map[string]map[string]any{"errcheck": {"check-blank": true, "check-type-assertions": true}}},
	{"blank-asserts-verbose", map[string]map[string]any{"errcheck": {"check-blank": true, "check-type-assertions": true, "verbose": true}}},
	{"no-default-exclusions", map[string]map[string]any{"errcheck": {"check-blank": true, "disable-default-exclusions": true}}},
	{"exclude-functions", map[string]map[string]any{"errcheck": {"check-blank": true, "exclude-functions": []any{"main.a", "(main.ErrorMakerInterface).MakeNilError", "custom_excludes.ErrorMakerInterface.MakeNilError", "(*os.File).Close", "os.Remove", "fmt.Fprintf(*bytes.Buffer)", "io.Copy(os.Stdout)"}}}},
	{"modernize-disable", map[string]map[string]any{"modernize": {"disable": []any{"any", "slicescontains", "nosuch"}}}},
	{"rowserrcheck-packages", map[string]map[string]any{"rowserrcheck": {"packages": []any{"example.com/rowserrcheckpkg/db", "github.com/jmoiron/sqlx"}}}},
	{"goconst-low", map[string]map[string]any{"goconst": {"min-len": 2, "min-occurrences": 2, "numbers": true, "min": 1, "max": 1000, "match-constant": true, "find-duplicates": true, "eval-const-expressions": true, "ignore-calls": false}}},
	{"cyclop-options", map[string]map[string]any{"cyclop": {"max-complexity": 3, "package-average": 5}}},
	{"gomoddirectives-strict", map[string]map[string]any{"gomoddirectives": {"exclude-forbidden": true, "ignore-forbidden": true, "toolchain-forbidden": true, "tool-forbidden": true, "go-debug-forbidden": true, "check-module-path": true}}},
	{"gocritic-enable-all", map[string]map[string]any{"gocritic": {"enable-all": true}}},
	{"gocritic-some", map[string]map[string]any{"gocritic": {"disable-all": true, "enabled-checks": []any{"elseif", "typeSwitchVar", "appendAssign", "unslice", "ruleguard"}}}},
	{"gocritic-params", map[string]map[string]any{"gocritic": {"settings": map[string]any{"underef": map[string]any{"skipRecvDeref": false}, "elseif": map[string]any{"skipBalanced": false}, "ifElseChain": map[string]any{"minThreshold": 3}, "captLocal": map[string]any{"paramsOnly": false}}}}},
	{"revive-arguments", map[string]map[string]any{"revive": {"confidence": 0.1, "directives": []any{map[string]any{"name": "specify-disable-reason", "severity": "warning"}}, "rules": []any{
		map[string]any{"name": "exported", "arguments": []any{"checkPrivateReceivers", "sayRepetitiveInsteadOfStutters"}},
		map[string]any{"name": "unused-parameter", "arguments": []any{map[string]any{"allowRegex": "^_"}}},
		map[string]any{"name": "var-naming", "arguments": []any{[]any{"ID"}, []any{"VM"}}},
		map[string]any{"name": "receiver-naming", "arguments": []any{map[string]any{"maxLength": 2}}},
		map[string]any{"name": "blank-imports"}, map[string]any{"name": "dot-imports"}, map[string]any{"name": "error-strings"},
		map[string]any{"name": "indent-error-flow", "exclude": []any{"TEST"}},
	}}}},
	{"errchkjson-options", map[string]map[string]any{"errchkjson": {"check-error-free-encoding": true, "report-no-exported": true}}},
	{"protogetter-skip-any-generated", map[string]map[string]any{"protogetter": {"skip-any-generated": true}}},
	{"unqueryvet-options", map[string]map[string]any{"unqueryvet": {"check-n1": true, "check-sql-injection": true, "check-tx-leaks": true, "allowed-patterns": []any{`(?i)SELECT \* FROM audit\..*`}, "ignored-functions": []any{"Query"}}}},
	{"unqueryvet-no-sql-builders", map[string]map[string]any{"unqueryvet": {"check-sql-builders": false}}},
	{"unqueryvet-some-sql-builders", map[string]map[string]any{"unqueryvet": {"sql-builders": map[string]any{"squirrel": false, "gorm": false, "sqlx": false, "ent": false}}}},
	{"unqueryvet-other-sql-builders", map[string]map[string]any{"unqueryvet": {"sql-builders": map[string]any{"pgx": false, "bun": false, "sqlboiler": false, "jet": false}}}},
	{"unqueryvet-syntax", map[string]map[string]any{"unqueryvet": {"vxc-types-info": false, "check-sql-injection": true}}},
	{"maintidx-options", map[string]map[string]any{"maintidx": {"under": 100}}},
	{"revive-group-1", map[string]map[string]any{"revive": {"confidence": 0.1, "rules": []any{
		map[string]any{"name": "empty-lines"}, map[string]any{"name": "unnecessary-format"}, map[string]any{"name": "useless-fallthrough"},
		map[string]any{"name": "line-length-limit", "arguments": []any{map[string]any{"max": 60, "excludes": []any{"^//"}}}},
		map[string]any{"name": "exported"}, map[string]any{"name": "var-naming"},
	}}}},

	{"godot-scope", map[string]map[string]any{"godot": {"scope": "all", "capital": true, "period": false, "exclude": []any{"^TODO"}}}},
	{"godot-toplevel", map[string]map[string]any{"godot": {"scope": "toplevel"}}},
	{"godoclint-options", map[string]map[string]any{"godoclint": {"default": "all", "options": map[string]any{"max-len": map[string]any{"length": 60}}}}},
	{"dupl-threshold", map[string]map[string]any{"dupl": {"threshold": 12}}},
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
	{"gosec-includes", map[string]map[string]any{"gosec": {"includes": []any{"G101", "g404", " G104 ", "G115", "G304", "G701", ""}}}},
	{"gosec-excludes", map[string]map[string]any{"gosec": {"excludes": []any{"G101", "G104", "G115", "g404", "G703"}}}},
	{"gosec-severity-high", map[string]map[string]any{"gosec": {"severity": "high"}}},
	{"gosec-levels-medium", map[string]map[string]any{"gosec": {"severity": "Medium", "confidence": "medium"}}},
	{"gosec-confidence-high", map[string]map[string]any{"gosec": {"confidence": "HIGH"}}},
	{"gosec-nosec", map[string]map[string]any{"gosec": {"config": map[string]any{"global": map[string]any{"nosec": true}}}}},
	{"gosec-nosec-off", map[string]map[string]any{"gosec": {"config": map[string]any{"global": map[string]any{"nosec": false}}}}},
	{"gosec-show-ignored", map[string]map[string]any{"gosec": {"config": map[string]any{"global": map[string]any{"show-ignored": true}}}}},
	{"gosec-audit", map[string]map[string]any{"gosec": {"config": map[string]any{"global": map[string]any{"audit": "enabled"}}}}},
	{"gosec-nosec-tag", map[string]map[string]any{"gosec": {"config": map[string]any{"Global": map[string]any{"#nosec": "#mine", "NOSEC": "false"}}}}},
	{"gosec-nosec-required", map[string]map[string]any{"gosec": {"config": map[string]any{"global": map[string]any{"nosec-require-rules": true, "nosec-require-justification": "enabled"}}}}},
	{"gosec-g101", map[string]map[string]any{"gosec": {"config": map[string]any{"G101": map[string]any{"pattern": "(?i)example|passwd|pwd", "ignore_entropy": true, "truncate": "32", "min_entropy_length": "4"}}}}},
	{"gosec-g101-entropy", map[string]map[string]any{"gosec": {"config": map[string]any{"g101": map[string]any{"entropy_threshold": "20", "per_char_threshold": "2.0", "min_entropy_length": 6}}}}},
	{"gosec-g104", map[string]map[string]any{"gosec": {"config": map[string]any{"global": map[string]any{"audit": true}, "G104": map[string]any{"ioutil": []any{"WriteFile"}, "os": []any{"Remove"}, "strconv": "Atoi"}}}}},
	{"gosec-g111-g117", map[string]map[string]any{"gosec": {"config": map[string]any{"G111": map[string]any{"pattern": `http\.Dir\("\/tmp"\)`}, "G117": map[string]any{"pattern": "(?i)custom[_-]?secret"}}}}},
	{"gosec-modes", map[string]map[string]any{"gosec": {"config": map[string]any{"G301": "0777", "G302": "0o600", "G306": "0644", "G307": "0600"}}}},
	{"gosec-modes-strict", map[string]map[string]any{"gosec": {"concurrency": 4, "config": map[string]any{"g301": "0700", "G302": "0400", "G306": 384, "G307": "0o644", "G303": "x"}}}},
}

// FlagsetVariants are the settings of the flag sets, each run only on the fixtures under the directory of its name.
var FlagsetVariants = []Variant{
	{"warn-funcs", map[string]map[string]any{"printf": {"funcs": []any{"Warn", "Warnf"}}}},
	{"println", map[string]map[string]any{"findcall": {"name": "println"}}},
	{"allow-binding-decl", map[string]map[string]any{"inline": {"allow_binding_decl": true}}},
	{"declare-shadow", map[string]map[string]any{"predeclared": {"mode": []any{"declare", "shadow"}}}},
	{"declare-shadow-qualified", map[string]map[string]any{"predeclared": {"mode": []any{"declare", "shadow"}, "qualified-name": true}}},
	{"declare-shadow-ignore", map[string]map[string]any{"predeclared": {"ignore": []any{"complex", "print", "max", "len"}, "mode": []any{"declare", "shadow"}}}},
	{"check-consumption", map[string]map[string]any{"bodyclose": {"check-consumption": true}}},
	{"always", map[string]map[string]any{"makezero": {"always": true}}},
	{"disableerrorchecks", map[string]map[string]any{"spancheck": {"checks": []any{"end", "record-error", "set-status"}, "ignore-check-signatures": []any{"telemetry.Record", "recordErr"}}}},
	{"enableall", map[string]map[string]any{"spancheck": {"checks": []any{"end", "record-error", "set-status"}, "extra-start-span-signatures": []any{"util.TestStartTrace:opentelemetry", "enableall.testStartTrace:opencensus"}}}},
	{"min-complexity-0", map[string]map[string]any{"gocognit": {"min-complexity": 0}}},
	{"min-complexity-3", map[string]map[string]any{"gocognit": {"min-complexity": 3}}},
	{"constructor-check", map[string]map[string]any{"funcorder": {"constructor": true, "struct-method": false}}},
	{"constructor-check-alphabetical", map[string]map[string]any{"funcorder": {"constructor": true, "struct-method": false, "alphabetical": true}}},
	{"struct-method-check", map[string]map[string]any{"funcorder": {"constructor": false, "struct-method": true}}},
	{"struct-method-check-alphabetical", map[string]map[string]any{"funcorder": {"constructor": false, "struct-method": true, "alphabetical": true}}},
	{"function-order", map[string]map[string]any{"funcorder": {"function": true}}},
	{"simple-alphabetical", map[string]map[string]any{"funcorder": {"alphabetical": true}}},
	{"errorlint-base", map[string]map[string]any{"errorlint": {"errorf": false}}},
	{"errorlint-go119", map[string]map[string]any{"errorlint": {"errorf": true, "errorf-multi": false}}},
	{"errorlint-allowed", map[string]map[string]any{"errorlint": {"errorf": false, "allowed-errors": []any{map[string]any{"err": "io.EOF", "fun": "example.com/pkg.Read"}}}}},
	{"errorlint-wildcard", map[string]map[string]any{"errorlint": {"errorf": false, "allowed-errors-wildcard": []any{map[string]any{"err": "example.com/pkg.ErrMagic", "fun": "example.com/pkg.Magic"}}}}},
	{"exhaustruct-main", map[string]map[string]any{"exhaustruct": {"include": []any{`.*[Tt]est.*`, `.*External`, `.*Embedded`, `.*\.<anonymous>`}, "exclude": []any{`.*Excluded$`, `e\.<anonymous>`}}}},
	{"exhaustruct-empty-global", map[string]map[string]any{"exhaustruct": {"allow-empty": true}}},
	{"exhaustruct-empty-returns", map[string]map[string]any{"exhaustruct": {"allow-empty-returns": true}}},
	{"exhaustruct-empty-declarations", map[string]map[string]any{"exhaustruct": {"allow-empty-declarations": true}}},
	{"exhaustruct-empty-patterns", map[string]map[string]any{"exhaustruct": {"allow-empty-rx": []any{`.*Allowed.*`, `.*Nested.*`}}}},
	{"fatcontext-structpointer", map[string]map[string]any{"fatcontext": {"check-struct-pointers": true}}},
	{"fatcontext-noloops", map[string]map[string]any{"fatcontext": {"check-loops": false}}},
	{"fatcontext-nofunclit", map[string]map[string]any{"fatcontext": {"check-function-literals": false}}},
	{"checksumtype-notdefault", map[string]map[string]any{"gochecksumtype": {"default-signifies-exhaustive": false}}},
	{"checksumtype-shared", map[string]map[string]any{"gochecksumtype": {"default-signifies-exhaustive": false, "include-shared-interfaces": true}}},
	{"fix", map[string]map[string]any{"embeddedstructfieldcheck": {"empty-line": true}}},
	{"forbid-mutex", map[string]map[string]any{"embeddedstructfieldcheck": {"forbid-mutex": true}}},
	{"t", map[string]map[string]any{"paralleltest": {}}},
	{"ignoremissingsubtests", map[string]map[string]any{"paralleltest": {"ignore-missing-subtests": true}}},
	{"cleanup", map[string]map[string]any{"paralleltest": {"check-cleanup": true}}},
	{"default", map[string]map[string]any{"mnd": {}}},
	{"ignored-functions", map[string]map[string]any{"mnd": {"checks": []any{"argument"}, "ignored-functions": []any{"math.*", "make"}}}},
	{"ignored-numbers", map[string]map[string]any{"mnd": {"checks": []any{"assign", "argument"}, "ignored-numbers": []any{"1000", "1234_567_890", "3.14159264"}}}},
	{"ignored-files", map[string]map[string]any{"mnd": {"checks": []any{"argument"}, "ignored-files": []any{"ignored1", "ignored2"}}}},
	{"allow-block", map[string]map[string]any{"gomodguard": {"allowed": map[string]any{"modules": []any{"gopkg.in/yaml.v3", "github.com/ryancurrah/gomodguard"}, "domains": []any{"golang.org"}}, "blocked": map[string]any{"modules": []any{map[string]any{"github.com/uudashr/go-module": map[string]any{"recommendations": []any{"golang.org/x/mod"}, "reason": "`mod` is the official go.mod parser library."}}, map[string]any{"github.com/gofrs/uuid": map[string]any{"recommendations": []any{"github.com/ryancurrah/gomodguard"}, "reason": "testing if module is not blocked when it is recommended."}}}, "versions": []any{map[string]any{"github.com/mitchellh/go-homedir": map[string]any{"version": "<= 1.1.0", "reason": "testing if blocked version constraint works."}}}, "local-replace-directives": true}}}},
	{"aliases", map[string]map[string]any{"importas": {"alias": []any{map[string]any{"pkg": "fmt", "alias": "fff"}, map[string]any{"pkg": "os", "alias": "stdos"}, map[string]any{"pkg": "io", "alias": "iio"}}}}},
	{"disallow-unaliased", map[string]map[string]any{"importas": {"no-unaliased": true, "alias": []any{map[string]any{"pkg": "fmt", "alias": "fff"}, map[string]any{"pkg": "os", "alias": "stdos"}, map[string]any{"pkg": "io", "alias": "iio"}}}}},
	{"disallow-extra", map[string]map[string]any{"importas": {"no-extra-aliases": true}}},
	{"detect-opposite", map[string]map[string]any{"nilnil": {"detect-opposite": true}}},
	{"checked-types", map[string]map[string]any{"nilnil": {"detect-opposite": true, "checked-types": []any{"chan", "map"}}}},
	{"pointers-only", map[string]map[string]any{"nilnil": {"checked-types": []any{"ptr", "uintptr"}}}},
	{"multiple-nils", map[string]map[string]any{"nilnil": {"only-two": false}}},
	{"multiple-nils-and-opposite", map[string]map[string]any{"nilnil": {"only-two": false, "detect-opposite": true}}},
	{"with-loop-other-ops", map[string]map[string]any{"perfsprint": {"loop-other-ops": true}}},
	{"with-err-error", map[string]map[string]any{"perfsprint": {"err-error": true}}},
	{"without-int-conversion", map[string]map[string]any{"perfsprint": {"int-conversion": false}}},
	{"without-sprint1", map[string]map[string]any{"perfsprint": {"sprintf1": false}}},
	{"without-errorf", map[string]map[string]any{"perfsprint": {"errorf": false}}},
	{"for-loops", map[string]map[string]any{"prealloc": {"for-loops": true}}},

	{"nestif-min-1", map[string]map[string]any{"nestif": {"min-complexity": 1}}},
	{"cyclo-min-1", map[string]map[string]any{"gocyclo": {"min-complexity": 1}}},
	{"usestdlibvars-all", map[string]map[string]any{"usestdlibvars": {"time-date-month": true, "time-weekday": true, "time-month": true, "time-layout": true, "crypto-hash": true, "default-rpc-path": true, "sql-isolation-level": true, "tls-signature-scheme": true, "constant-kind": true}}},
	{"tagalign-align-only", map[string]map[string]any{"tagalign": {"sort": false}}},
	{"tagalign-sort-only", map[string]map[string]any{"tagalign": {"align": false}}},
	{"tagalign-sort-order", map[string]map[string]any{"tagalign": {"align": false, "order": []any{"xml", "json", "yaml"}}}},
	{"tagalign-align-sort-order", map[string]map[string]any{"tagalign": {"order": []any{"json", "yaml", "xml"}}}},
	{"tagalign-strict", map[string]map[string]any{"tagalign": {"order": []any{"json", "yaml", "xml"}, "strict": true}}},
	{"tagalign-single-field", map[string]map[string]any{"tagalign": {"sort": false}}},
	{"tagalign-bad-syntax", map[string]map[string]any{"tagalign": {"sort": false}}},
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
	{"blocked-exact", map[string]map[string]any{"gomodguard_v2": {"blocked": []any{
		map[string]any{"module": "github.com/mod/blocked"},
		map[string]any{"module": "github.com/mod/versioned", "version": "< 2.0.0", "reason": "too old."},
		map[string]any{"module": "github.com/mod/newer", "version": "< 1.0.0"},
		map[string]any{"module": "github.com/mod/rec1", "recommendations": []any{"github.com/mod/better"}},
		map[string]any{"module": "github.com/mod/rec2", "version": ">= 1.0.0", "recommendations": []any{"github.com/mod/a", "github.com/mod/b"}, "reason": "100% sure"},
		map[string]any{"module": "github.com/mod/rec3", "recommendations": []any{"github.com/mod/a", "github.com/mod/b", "github.com/mod/c"}, "reason": "use ours"},
		map[string]any{"module": "github.com/mod/exempt", "recommendations": []any{"example.com"}},
	}}}},
	{"blocked-tiers", map[string]map[string]any{"gomodguard_v2": {"blocked": []any{
		map[string]any{"module": "github.com/pfx/", "match-type": "prefix", "reason": "any prefix"},
		map[string]any{"module": "github.com/pfx/deep", "match-type": "prefix", "reason": "deepest prefix"},
		map[string]any{"module": "github.com/pfx/exact", "match-type": "exact", "reason": "exact wins"},
		map[string]any{"module": `^github\.com/rx/(one|two)$`, "match-type": "regex", "reason": "regex one"},
		map[string]any{"module": `^github\.com/rx/.*`, "match-type": "regex", "reason": "regex any"},
		map[string]any{"module": "GitHub.com/CaseMod", "match-type": "prefix"},
	}}}},
	{"allowed", map[string]map[string]any{"gomodguard_v2": {
		"allowed": []any{
			map[string]any{"module": "github.com/ok/exact"},
			map[string]any{"module": "github.com/ok/exact2"},
			map[string]any{"module": "github.com/ok/versioned", "version": ">= 1.0.0, < 2.0.0"},
			map[string]any{"module": "github.com/ok/strict", "version": "< 1.0.0"},
			map[string]any{"module": "github.com/ok/pfx", "match-type": "prefix"},
			map[string]any{"module": `^github\.com/rx/.*`, "match-type": "regex", "version": "> 1.0.0"},
		},
		"blocked": []any{map[string]any{"module": "github.com/ok/exact2"}},
	}}},
	{"local-replace", map[string]map[string]any{"gomodguard_v2": {"local-replace-directives": true}}},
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
	{"matchtext", map[string]map[string]any{"forbidigo": {"forbid": []any{
		`^(fmt\.Print(|f|ln)|print|println)$`, `^pkg\.Forbidden$`, `^Shiny`, `^AlsoShiny`, `^renamed\.Forbidden`,
	}}}},
	{"expandtext", map[string]map[string]any{"forbidigo": {"analyze-types": true, "forbid": []any{
		`^(fmt\.Print(|f|ln)|print|println)$`,
		map[string]any{"p": `^pkg\.Forbidden$`, "pkg": `^example.com/some/pkg$`},
		map[string]any{"p": `^pkg\.CustomType.*Forbidden.*$`, "pkg": `^example.com/some/pkg$`},
		map[string]any{"p": `^pkg\.CustomInterface.*Forbidden$`, "pkg": `^example.com/some/pkg$`},
		map[string]any{"p": `^Shiny`, "pkg": `^example.com/some/thing$`},
		map[string]any{"p": `^AlsoShiny`},
		map[string]any{"p": `myCustomStruct\..*Forbidden`, "pkg": `^expandtext$`},
		map[string]any{"p": `myCustomInterface\.AlsoForbidden`, "pkg": `^expandtext$`},
		map[string]any{"p": `renamed\.Forbidden`, "pkg": `^example.com/some/renamedpkg$`},
		map[string]any{"p": `renamed\.Struct.Forbidden`, "pkg": `^example.com/some/renamedpkg$`},
		map[string]any{"p": `^error\.Error$`},
	}}}},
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
	{"opaque", map[string]map[string]any{"iface": {"enable": []any{"opaque"}}}},
	{"unexported", map[string]map[string]any{"iface": {"enable": []any{"unexported"}}}},
	{"unused", map[string]map[string]any{"iface": {"enable": []any{"unused"}}}},
	{"unused-exclude", map[string]map[string]any{"iface": {"enable": []any{"unused"}, "settings": map[string]any{"unused": map[string]any{"exclude": "example.com/excludepkg"}}}}},
	{"unusedmethod", map[string]map[string]any{"iface": {"enable": []any{"unusedmethod"}}}},
	{"unusedmethod-exclude", map[string]map[string]any{"iface": {"enable": []any{"unusedmethod"}, "settings": map[string]any{"unusedmethod": map[string]any{"exclude": "example.com/excludepkg"}}}}},
	{"enable-all", map[string]map[string]any{"iface": {"enable": []any{"identical", "opaque", "unexported", "unused", "unusedmethod"}}}},
	{"nerd", map[string]map[string]any{"iface": {"enable": []any{"identical", "opaque", "unexported", "unused", "unusedmethod"}, "settings": map[string]any{
		"identical":    map[string]any{"nerd": true},
		"opaque":       map[string]any{"nerd": true},
		"unexported":   map[string]any{"nerd": true},
		"unused":       map[string]any{"nerd": true},
		"unusedmethod": map[string]any{"nerd": true},
	}}}},
	{"report-individual", map[string]map[string]any{"iotamixing": {"report-individual": true}}},
	{"skip-single-param", map[string]map[string]any{"inamedparam": {"skip-single-param": true}}},
	{"max-func-lines", map[string]map[string]any{"nakedret": {"max-func-lines": 0}}},
	{"checks-on", map[string]map[string]any{"decorder": {"disable-dec-num-check": false, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"custom-dec-order", map[string]map[string]any{"decorder": {"dec-order": "const,var", "disable-dec-num-check": false, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"disabled-dec-num-check", map[string]map[string]any{"decorder": {"disable-dec-num-check": true, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"disabled-const-dec-num-check", map[string]map[string]any{"decorder": {"disable-dec-num-check": false, "disable-const-dec-num-check": true, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"disabled-type-dec-num-check", map[string]map[string]any{"decorder": {"disable-dec-num-check": false, "disable-type-dec-num-check": true, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"disabled-var-dec-num-check", map[string]map[string]any{"decorder": {"disable-dec-num-check": false, "disable-var-dec-num-check": true, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"custom-dec-order-all", map[string]map[string]any{"decorder": {"dec-order": "func ,const,   var ,type", "disable-dec-num-check": false, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"disabled-dec-order-check", map[string]map[string]any{"decorder": {"disable-dec-num-check": false, "disable-dec-order-check": true, "disable-init-func-first-check": false}}},
	{"disabled-init-func-first-check", map[string]map[string]any{"decorder": {"disable-dec-num-check": false, "disable-dec-order-check": false, "disable-init-func-first-check": true}}},
	{"ignore-underscore-vars", map[string]map[string]any{"decorder": {"ignore-underscore-vars": true, "disable-dec-num-check": false, "disable-dec-order-check": false, "disable-init-func-first-check": false}}},
	{"ignore-the", map[string]map[string]any{"dupword": {"ignore": "the"}}},
	{"ignore-the-and", map[string]map[string]any{"dupword": {"ignore": "the,and"}}},
	{"ignore-anything", map[string]map[string]any{"dupword": {"ignore": "anything"}}},
	{"skip-raw-strings", map[string]map[string]any{"dupword": {"skip-raw-strings": true}}},
	{"comments-only", map[string]map[string]any{"dupword": {"comments-only": true}}},
	{"check-alias", map[string]map[string]any{"copyloopvar": {"check-alias": true}}},
	{"lri-only", map[string]map[string]any{"bidichk": {"left-to-right-isolate": true}}},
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

// FlagsetChecks are the checks whose own upstream test data may live only under their flag sets.
var FlagsetChecks = map[string]bool{"exhaustive": true, "importas": true, "prealloc": true, "embeddedstructfieldcheck": true, "bodyclose": true, "nlreturn": true, "whitespace": true, "gocognit": true, "funlen": true, "iface": true, "decorder": true, "nakedret": true, "paralleltest": true, "mnd": true, "gomodguard": true, "exhaustruct_v5": true, "errorlint": true, "exhaustruct": true, "fatcontext": true, "gochecksumtype": true, "nestif": true, "gocyclo": true, "usestdlibvars": true, "predeclared": true, "forbidigo": true, "tagalign": true, "gomodguard_v2": true, "findcall": true, "printf": true, "inline": true}

var annotatedFlagsets = map[string]bool{"bodyclose": true, "makezero": true, "spancheck": true, "exhaustruct_v5": true, "errorlint": true, "exhaustruct": true, "fatcontext": true, "gochecksumtype": true}

// FlagsetRuns returns the flag set of the name as the only run of its fixtures, and fails when it is not ported.
func FlagsetRuns(t *testing.T, name string) []Variant {
	t.Helper()
	for _, v := range FlagsetVariants {
		if v.Name == name {
			return []Variant{v}
		}
	}
	t.Fatalf("no flag set %q is ported to the oracle", name)
	return nil
}

var variantPairs = func() map[string][]Pair {
	out := map[string][]Pair{}
	for _, v := range append(slices.Clone(Variants), FlagsetVariants...) {
		as, err := typed.Select(slices.Sorted(maps.Keys(v.Settings)))
		if err != nil {
			panic(err)
		}
		pairs, err := Configure(as, v.Settings)
		if err != nil {
			panic(err)
		}
		for _, p := range pairs {
			name := p.Got.Name
			p.Facts = facts[name]
			if govetGlobalFlags[name] {
				p.Want = guardGovetFlags(name, p.Want, hostedRegistry[name].Configure, v.Settings[name])
				p.Got = guardGovetFlags(name, p.Got, typed.Registry[name].Configure, v.Settings[name])
			}
			out[v.Name] = append(out[v.Name], p)
		}
	}
	for name := range govetGlobalFlags {
		if _, err := hostedRegistry[name].Configure(nil); err != nil {
			panic(err)
		}
		if _, err := typed.Registry[name].Configure(nil); err != nil {
			panic(err)
		}
	}
	return out
}()

var govetGlobalFlags = map[string]bool{"printf": true, "findcall": true, "inline": true}

var govetFlagMu sync.Mutex

func guardGovetFlags(name string, a *analysis.Analyzer, configure func(map[string]any) (*analysis.Analyzer, error), settings map[string]any) *analysis.Analyzer {
	b := *a
	b.Run = func(pass *analysis.Pass) (result any, err error) {
		govetFlagMu.Lock()
		defer govetFlagMu.Unlock()
		if _, err := configure(settings); err != nil {
			return nil, err
		}
		defer func() {
			if _, resetErr := configure(nil); resetErr != nil {
				err = errors.Join(err, fmt.Errorf("reset %s flags: %w", name, resetErr))
			}
		}()
		return a.Run(pass)
	}
	return &b
}

// Pairs returns the hosted and native analyzers the variant configures, built once when the package starts.
func (v Variant) Pairs(t *testing.T) []Pair {
	t.Helper()
	return variantPairs[v.Name]
}

// Oracles returns, for each pair, the analyzer that runs both sides and the verdict it fills, by check name.
func Oracles(pairs []Pair) (map[string]*Verdict, []typed.Analyzer) {
	verdicts := map[string]*Verdict{}
	var as []typed.Analyzer
	for _, p := range pairs {
		verdicts[p.Want.Name] = &Verdict{}
		as = append(as, oracle(p, verdicts[p.Want.Name]))
	}
	return verdicts, as
}

// Compare runs the oracles of the pairs on every package under dir and fails the test on a load or type error.
func Compare(t *testing.T, dir string, loader typed.Loader, pairs []Pair) (map[string]*Verdict, typed.Result) {
	t.Helper()
	return CompareIn(t, dir, []string{"./..."}, loader, pairs)
}

// CompareIn is Compare over the packages the patterns match under dir.
func CompareIn(t *testing.T, dir string, patterns []string, loader typed.Loader, pairs []Pair) (map[string]*Verdict, typed.Result) {
	t.Helper()
	return compareAllowing(t, dir, patterns, loader, pairs, false)
}

// IllTypedSample reports a check whose upstream fixtures are snippets that do not type-check. The oracle still
// compares what a syntax analyzer reports on them.
func IllTypedSample(check string) bool { return check == "wsl" }

func compareAllowing(t *testing.T, dir string, patterns []string, loader typed.Loader, pairs []Pair, illTyped bool) (map[string]*Verdict, typed.Result) {
	t.Helper()
	verdicts, as := Oracles(pairs)
	if len(as) == 0 {
		return verdicts, typed.Result{}
	}
	var sc *config.Config
	for _, p := range pairs {
		if p.Staticcheck != nil {
			sc = p.Staticcheck
		}
	}
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: patterns, Analyzers: as, Loader: loader, Levers: typed.AllLevers(), Staticcheck: sc})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("%s: %d errors, first: %v", dir, len(res.Errors), res.Errors[0])
	}
	if err := typeErrors(dir, res, illTyped); err != nil {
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

// MachineIndependent strips from s the module directory, the build cache, temporary test directories, the user's
// directories and GOROOT, so a recorded line reads the same on every machine.
func MachineIndependent(s, dir string) string {
	wd, err := os.Getwd()
	if err != nil {
		wd = ""
	}
	return machineIndependentOn(s, dir, wd, goRoot())
}

func machineIndependentOn(s, dir, wd, goroot string) string {
	return withoutCache(relocated(s, dir, wd, goroot), dir, goCache())
}

func relocated(s, dir, wd, goroot string) string {
	if wd != "" {
		if rel, err := filepath.Rel(wd, dir); err == nil && rel != "." {
			s = strings.ReplaceAll(s, rel+string(filepath.Separator), "")
		}
	}
	if goroot != "" {
		s = strings.ReplaceAll(s, goroot+string(filepath.Separator), "$GOROOT"+string(filepath.Separator))
	}
	return s
}

func withoutCache(s, dir, cache string) string {
	s = strings.ReplaceAll(s, dir+string(filepath.Separator), "")
	if cache != string(filepath.Separator) {
		s = strings.ReplaceAll(s, cache, "go-build/")
	}
	s = userDirs().Replace(anyGoBuild.ReplaceAllString(anyTempModule.ReplaceAllString(s, ""), "go-build/"))
	return cgoPrefix.ReplaceAllString(cgoFile.ReplaceAllString(s, "go-build/cgo-d"), "_cgo_X_")
}

var cgoOutput = regexp.MustCompile(`go-build/[0-9a-f]{2}/[0-9a-f]{64}-d`)

var unannotated = map[string]bool{"godot": true, "godoclint": true, "revive": true}

// Compare runs the pairs on a module of the fixture and, on an upstream fixture of an annotated check, checks the
// expectations its files annotate.
func (f Fixture) Compare(t *testing.T, pairs []Pair) map[string]*Verdict {
	t.Helper()
	return f.CompareAs(t, pairs, f.Set == "upstream" && !unannotated[f.Check])
}

// CompareAs runs the pairs on a module of the fixture, checks its annotated expectations when annotate is set, and
// makes every line machine-independent.
func (f Fixture) CompareAs(t *testing.T, pairs []Pair, annotate bool) map[string]*Verdict {
	t.Helper()
	dir := f.Module(t)
	verdicts, res := compareAllowing(t, dir, []string{"./..."}, f.Loader(t, dir), pairs, IllTypedSample(f.Check))
	if annotate && !unannotated[f.Check] && slices.ContainsFunc(pairs, func(p Pair) bool {
		return p.Want == hosted[f.Check] || f.Flags != "" && annotatedFlagsets[f.Check] && p.Want.Name == f.Check
	}) {
		annotatedWhere(t, dir, f.Check, res, func(message string) bool { return !gocriticOptInNote(f.Check, message) })
		f.annotatedOptIn(t, dir)
	}
	for _, v := range verdicts {
		for _, list := range [][]string{v.Hosted, v.Diffs} {
			for i := range list {
				list[i] = MachineIndependent(list[i], dir)
				if f.Check == "godot" {
					list[i] = cgoOutput.ReplaceAllString(list[i], "go-build/cgo-d")
				}
			}
		}
	}
	return verdicts
}

const noDiagnostics = ".no-diagnostics"

// Uncompared returns an error when the check of the fixture compared no diagnostic and its .no-diagnostics file does
// not say why.
func (f Fixture) Uncompared(verdicts map[string]*Verdict) error {
	v, ok := verdicts[f.Check]
	if !ok {
		if hosted[f.Check] == nil {
			return nil
		}
		return fmt.Errorf("%s: the oracle runs no pair for %s here", f.Dir, f.Check)
	}
	if v.Compared > 0 {
		return nil
	}
	b, err := os.ReadFile(filepath.Clean(filepath.Join(f.Dir, noDiagnostics)))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %s compared zero diagnostics; fix the fixture, or record why it has none in %s", f.Dir, f.Check, filepath.Join(f.Dir, noDiagnostics))
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(b)) == "" {
		return fmt.Errorf("%s: %s is empty; it must say why the fixture compares no diagnostics", filepath.Join(f.Dir, noDiagnostics), noDiagnostics)
	}
	return nil
}

var unowned = map[string]bool{"config": true}

func (f Fixture) owner(t *testing.T) string {
	t.Helper()
	if unowned[f.Check] {
		return ""
	}
	if hosted[f.Check] == nil {
		t.Fatalf("the fixture %s is named after no registered analyzer, so no rule owns it", f.Dir)
	}
	return f.Check
}

// Selected reports whether -oracle.rules leaves the check of the fixture in; a fixture no rule owns always runs.
func (f Fixture) Selected(t *testing.T) bool {
	t.Helper()
	return unowned[f.Check] || Selected(t, f.Check)
}

var gocriticOptIn = map[string]bool{
	"appendCombine":    true,
	"deferInLoop":      true,
	"dupImport":        true,
	"dupOption":        true,
	"emptyFallthrough": true,
	"evalOrder":        true,
	"filepathJoin":     true,
	"hexLiteral":       true,
	"octalLiteral":     true,
	"sloppyReassign":   true,
	"builtinShadow":    true,
	"hugeParam":        true,
	"importShadow":     true,
	"nestingReduce":    true,
	"paramTypeCombine": true,
	"ptrToRefParam":    true,
	"rangeValCopy":     true,
	"typeUnparen":      true,
	"unnamedResult":    true,
	"unnecessaryBlock": true,
}

func gocriticOptInNote(check, message string) bool {
	name, _, found := strings.Cut(message, ": ")
	return check == "gocritic" && found && gocriticOptIn[name]
}

func (f Fixture) annotatedOptIn(t *testing.T, dir string) {
	t.Helper()
	if f.Check != "gocritic" {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(gocriticOptIn)) {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			continue
		}
		t.Run("enabled-"+name, func(t *testing.T) {
			settings := map[string]map[string]any{"gocritic": {"enabled-checks": []any{name}}}
			as, err := typed.Select([]string{"gocritic"})
			if err != nil {
				t.Fatal(err)
			}
			pairs, err := Configure(as, settings)
			if err != nil {
				t.Fatal(err)
			}
			verdicts, res := CompareIn(t, dir, []string{"./" + name + "/..."}, f.Loader(t, dir), pairs)
			for n, v := range verdicts {
				for _, d := range v.Diffs {
					t.Errorf("%s: %s", n, d)
				}
			}
			own := func(message string) bool { return strings.HasPrefix(message, name+": ") }
			reported := false
			for _, fd := range res.Findings {
				reported = reported || own(fd.Message)
			}
			if !reported {
				t.Errorf("%s reported nothing on its own test data of upstream", name)
			}
			annotatedWhere(t, filepath.Join(dir, name), f.Check, res, own)
		})
	}
}

// Recorded compares the hosted lines of the check that owns the fixture with its record of the label, or writes
// the record under -update.
func (f Fixture) Recorded(t *testing.T, label string, verdicts map[string]*Verdict) {
	t.Helper()
	f.record(t, label, verdicts, f.owner(t))
}

// RecordedAll is Recorded over the hosted lines of every check.
func (f Fixture) RecordedAll(t *testing.T, label string, verdicts map[string]*Verdict) {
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

func (f Fixture) record(t *testing.T, label string, verdicts map[string]*Verdict, owner string) {
	t.Helper()
	kept := func(rule string) bool { return owner == "" || rule == owner }
	var lines []string
	for name, v := range verdicts {
		if !kept(name) || !Selected(t, name) {
			continue
		}
		for _, d := range v.Hosted {
			lines = append(lines, name+" "+d)
		}
	}
	slices.Sort(lines)
	path := Testdata("recorded", f.Set, f.Check, f.Version+label+".txt")
	want, err := os.ReadFile(filepath.Clean(path))
	if *update {
		if err == nil && Filtering(t) {
			for _, l := range recordLines(want) {
				if kept(ruleOf(l)) && !Selected(t, ruleOf(l)) {
					lines = append(lines, l)
				}
			}
			slices.Sort(lines)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err != nil {
		t.Fatalf("no record of what the hosted analyzers report here; run the test with -update: %v", err)
	}
	if Filtering(t) {
		want = []byte(strings.Join(slices.DeleteFunc(recordLines(want), func(l string) bool { return !Selected(t, ruleOf(l)) }), "\n") + "\n")
	}
	if got := strings.Join(lines, "\n") + "\n"; string(want) != got {
		recorded := recordLines(want)
		t.Errorf("the hosted analyzers no longer report what %s records (run with -update after reading the difference)\nonly recorded: %q\nonly reported: %q", path, minus(recorded, lines), minus(lines, recorded))
	}
}

// RecordedHost is the GOOS/GOARCH the records were made on and the default target of a fixture.
const RecordedHost = "linux/amd64"

// PlatformBound gives the checks whose fixtures load under another environment the variable and its value.
var PlatformBound = map[string][2]string{"SA1027": {"GOARCH", "386"}}

// Loader is the package Loader with the environment PlatformBound gives the check of the fixture.
func (f Fixture) Loader(tb testing.TB, dir string) typed.Loader {
	tb.Helper()
	g := goList(tb, dir)
	if env, ok := PlatformBound[strings.ToUpper(f.Check)]; ok {
		g.Environ = append(g.Environ, env[0]+"="+env[1])
	}
	return g
}
