//go:build realcorpus

package app_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/app"
)

func realSources(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "internal_tools" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		if strings.Contains(src, "Code generated") || strings.Contains(src, "//go:build") || strings.Contains(src, "import \"C\"") {
			return nil
		}
		files[rel] = src
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTestGranularityHasNoFalseNegativeOnRealRepositories(t *testing.T) {
	dirs := os.Getenv("VXTEST_REAL_REPOS")
	if dirs == "" {
		t.Fatal("set VXTEST_REAL_REPOS to a colon-separated list of clean git checkouts with their modules downloaded")
	}
	want := 20
	if v, err := strconv.Atoi(os.Getenv("VXTEST_REAL_FAULTS")); err == nil {
		want = v
	}
	env(t)
	t.Setenv("VXTEST_CACHE", t.TempDir())
	var totalMissed int
	for _, dir := range strings.Split(dirs, ":") {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			files := realSources(t, dir)
			rng := rand.New(rand.NewPCG(1, 2))
			var faults []corpusFault
			if os.Getenv("VXTEST_REAL_CLASSES") != "" {
				faults = classFaults(files, rng)
			} else {
				faults = tokenFaults(files, func(string) string { return "" })
				rng.Shuffle(len(faults), func(i, j int) { faults[i], faults[j] = faults[j], faults[i] })
			}
			byClass := map[string][3]int{}
			_, baseline, _ := corpusRun(t, dir, []string{"./..."}, true, "-short")
			if os.Getenv("VXTEST_REAL_LEARN") != "" {
				var out, errOut bytes.Buffer
				if code := app.Test(t.Context(), dir, []string{"-learn", "./...", "--", "-short"}, &out, &errOut); code != 0 {
					t.Fatalf("learn exit %d\n%s\n%s", code, out.String(), errOut.String())
				}
				t.Log(strings.TrimSpace(out.String()))
			}
			var discarded, tried, detected, missed, ranTotal, pkgTotal, suite int
			for _, f := range faults {
				if detected >= want || tried >= 4*want {
					break
				}
				tried++
				src := files[f.file]
				write(t, dir, map[string]string{f.file: src[:f.at] + f.to + src[f.at+len(f.from):]})
				restore := func() {
					cmd := exec.CommandContext(t.Context(), "git", "checkout", "-q", "--", ".")
					cmd.Dir = dir
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("restore: %v\n%s", err, out)
					}
				}
				wantRan, wantFailed, broken := corpusRun(t, dir, []string{"./..."}, true, "-short")
				for k := range baseline {
					delete(wantFailed, k)
				}
				if broken || len(wantFailed) == 0 {
					restore()
					continue
				}
				gotRan, gotFailed, _ := corpusRun(t, dir, []string{"./..."}, false, "-short")
				restore()
				detected++
				c := byClass[f.class]
				c[0]++
				byClass[f.class] = c
				ranTotal += len(gotRan)
				suite += len(wantRan)
				pkgs := map[string]bool{}
				for k := range gotRan {
					pkg, _, _ := strings.Cut(k, "|")
					pkgs[pkg] = true
				}
				for k := range wantRan {
					if pkg, _, _ := strings.Cut(k, "|"); pkgs[pkg] {
						pkgTotal++
					}
				}
				for k := range wantFailed {
					if pkg, test, _ := strings.Cut(k, "|"); test == "" && packageHasFailedTest(wantFailed, pkg) {
						continue
					}
					if !gotFailed[k] {
						if _, again, _ := corpusRun(t, dir, []string{"./..."}, true, "-short"); !again[k] {
							t.Logf("discarded candidate: %s %s -> %s at %d: %s failed in the first go test run and vxtest did not run or fail it, and it passed in the second go test run (flaky failure)", f.file, f.from, f.to, f.at, k)
							discarded++
							continue
						}
						missed++
						c := byClass[f.class]
						c[1]++
						byClass[f.class] = c
						t.Errorf("false negative: %s %s -> %s at %d: go test fails %s, vxtest does not", f.file, f.from, f.to, f.at, k)
					}
				}
			}
			totalMissed += missed
			for _, class := range slices.Sorted(maps.Keys(byClass)) {
				t.Logf("%s class %s: %d detected by go test, %d missed by vxtest", filepath.Base(dir), class, byClass[class][0], byClass[class][1])
			}
			t.Logf("%s: %d faults detected by go test (of %d tried), missed by vxtest %d, discarded as flaky %d; vxtest ran %d tests, package granularity would run %d, the suite holds %d", filepath.Base(dir), detected, tried, missed, discarded, ranTotal, pkgTotal, suite)
		})
	}
	if totalMissed > 0 {
		t.Errorf("%d false negatives", totalMissed)
	}
}

var classPatterns = []struct {
	class, re, from, to string
}{
	{"guard", `(?m)^\s*(?:\} else )?if [^\n]* != nil \{$`, " != nil {", " == nil {"},
	{"guard", `(?m)^\s*if [^\n]* == nil \{$`, " == nil {", " != nil {"},
	{"guard", `(?m)^\s*if !\w+ \{$`, "if !", "if "},
	{"offbyone", `\w+ < len\(`, " < len(", " <= len("},
	{"offbyone", `\[1:\]`, "[1:]", "[2:]"},
	{"offbyone", `len\(\w+\) - 1`, "- 1", "- 2"},
	{"logic", ` && `, " && ", " || "},
	{"logic", `return true$`, "true", "false"},
	{"logic", `return false$`, "false", "true"},
}

func firstLiteral(src string, from, to int, name string) (int, string, string, bool) {
	fset := token.NewFileSet()
	file := fset.AddFile(name, fset.Base(), to-from)
	var sc scanner.Scanner
	sc.Init(file, []byte(src[from:to]), nil, 0)
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			return 0, "", "", false
		}
		off := from + file.Offset(pos)
		switch {
		case tok == token.INT:
			if n, err := strconv.ParseInt(lit, 0, 64); err == nil {
				return off, lit, strconv.FormatInt(n+1, 10), true
			}
		case tok == token.STRING && len(lit) > 2 && lit[0] == '"':
			return off + len(lit) - 1, `"`, `x"`, true
		case tok == token.IDENT && (lit == "true" || lit == "false"):
			return off, lit, map[string]string{"true": "false", "false": "true"}[lit], true
		}
	}
}

func declFaults(name, src string) []corpusFault {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	var out []corpusFault
	add := func(class string, pos, end token.Pos) {
		from, to := fset.Position(pos).Offset, fset.Position(end).Offset
		if at, f, t, ok := firstLiteral(src, from, to, name); ok {
			out = append(out, corpusFault{file: name, from: f, to: t, class: class, at: at})
		}
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			lines := fset.Position(d.End()).Line - fset.Position(d.Pos()).Line
			switch {
			case d.Recv == nil && d.Name.Name == "init":
				add("init", d.Body.Pos(), d.End())
			case d.Recv == nil && !d.Name.IsExported() && lines <= 12 && strings.Contains(src[fset.Position(d.Pos()).Offset:fset.Position(d.End()).Offset], "return "):
				add("helper", d.Body.Pos(), d.End())
			}
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				for _, sp := range d.Specs {
					if vs, ok := sp.(*ast.ValueSpec); ok && len(vs.Values) > 0 {
						add("init", vs.Values[0].Pos(), vs.End())
					}
				}
			}
		}
	}
	return out
}

func classFaults(files map[string]string, rng *rand.Rand) []corpusFault {
	byClass := map[string][]corpusFault{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		src := files[name]
		for _, p := range classPatterns {
			for _, loc := range regexp.MustCompile(p.re).FindAllStringIndex(src, -1) {
				if i := strings.Index(src[loc[0]:loc[1]], p.from); i >= 0 {
					byClass[p.class] = append(byClass[p.class], corpusFault{file: name, from: p.from, to: p.to, class: p.class, at: loc[0] + i})
				}
			}
		}
		for _, f := range declFaults(name, src) {
			byClass[f.class] = append(byClass[f.class], f)
		}
	}
	classes := slices.Sorted(maps.Keys(byClass))
	for _, c := range classes {
		list := byClass[c]
		rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	}
	var out []corpusFault
	for i := 0; ; i++ {
		any := false
		for _, c := range classes {
			if i < len(byClass[c]) {
				out = append(out, byClass[c][i])
				any = true
			}
		}
		if !any {
			return out
		}
	}
}
