package silentskip_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rules/silentskip"
)

const (
	fixtureRoot = "testdata/src/example.com/m"
	modulePath  = "example.com/m"
)

var wantPattern = regexp.MustCompile("`([^`]*)`")

type lineKey struct {
	file string
	line int
}

func check(tb testing.TB, fset *token.FileSet, name string, src []byte) []port.Finding {
	tb.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		tb.Fatalf("parse %s: %v", name, err)
	}
	rel, err := filepath.Rel(fixtureRoot, filepath.Dir(name))
	if err != nil {
		tb.Fatal(err)
	}
	pkg := modulePath
	if rel != "." {
		pkg += "/" + filepath.ToSlash(rel)
	}
	var out []port.Finding
	in := port.File{AST: f, Src: src, Test: strings.HasSuffix(name, "_test.go"), Path: name, PkgPath: pkg, Rel: strings.TrimPrefix(strings.TrimPrefix(pkg, modulePath), "/"), Module: modulePath}
	silentskip.Rule{}.Check(in, func(pos token.Pos, format string, args ...any) {
		out = append(out, port.Finding{Pos: fset.Position(pos), Rule: silentskip.Name, Message: fmt.Sprintf(format, args...)})
	})
	return out
}

func fixtures(tb testing.TB) []string {
	tb.Helper()
	var names []string
	err := filepath.WalkDir(fixtureRoot, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") {
			names = append(names, p)
		}
		return err
	})
	if err != nil || len(names) == 0 {
		tb.Fatalf("no fixtures: %v", err)
	}
	return names
}

func TestRuleMatchesTheWantAnnotations(t *testing.T) {
	for _, name := range fixtures(t) {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		want := map[lineKey][]*regexp.Regexp{}
		for i, line := range strings.Split(string(src), "\n") {
			_, spec, ok := strings.Cut(line, "// want ")
			if !ok {
				continue
			}
			for _, m := range wantPattern.FindAllStringSubmatch(spec, -1) {
				k := lineKey{name, i + 1}
				want[k] = append(want[k], regexp.MustCompile(m[1]))
			}
		}
		for _, f := range check(t, token.NewFileSet(), name, src) {
			k := lineKey{name, f.Pos.Line}
			idx := matchIndex(want[k], f.Message)
			if idx < 0 {
				t.Errorf("unexpected finding %s", f)
				continue
			}
			want[k] = append(want[k][:idx], want[k][idx+1:]...)
		}
		for k, rest := range want {
			for _, re := range rest {
				t.Errorf("%s:%d: missing finding matching %q", k.file, k.line, re)
			}
		}
	}
}

func matchIndex(res []*regexp.Regexp, msg string) int {
	for i, re := range res {
		if re.MatchString(msg) {
			return i
		}
	}
	return -1
}

func FuzzRule(f *testing.F) {
	for _, name := range fixtures(f) {
		src, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "f.go", src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return
		}
		silentskip.Rule{}.Check(port.File{AST: file, Src: src}, func(pos token.Pos, _ string, _ ...any) {
			if !pos.IsValid() {
				t.Fatalf("finding at an invalid position")
			}
		})
	})
}
