package selecttest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	corePkg = "example.com/fx/core"
	appPkg  = "example.com/fx/app"
	fixture = "testdata/fx"
)

var allFixtureTests = []string{
	corePkg + ".TestDouble", corePkg + ".TestTriple", corePkg + ".TestQuad",
	appPkg + ".TestVolume", appPkg + ".TestArea",
}

type repo struct {
	t   *testing.T
	dir string
	m   Map
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOPROXY", "off")
	dir := t.TempDir()
	if err := copyTree(fixture, dir); err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, dir: dir}
	r.git("init", "-q")
	r.commit("base")
	m, err := Record(t.Context(), dir, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	r.m = m
	return r
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func (r *repo) git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func (r *repo) commit(msg string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("-c", "user.name=vxaudit", "-c", "user.email=vxaudit@example.invalid", "commit", "-q", "-m", msg)
}

func (r *repo) read(file string) string {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.dir, file))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func (r *repo) write(file, content string) {
	r.t.Helper()
	if err := writeFile(filepath.Join(r.dir, file), content); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) replace(file, old, new string) {
	r.t.Helper()
	src := r.read(file)
	if n := strings.Count(src, old); n != 1 {
		r.t.Fatalf("%s: %q occurs %d times, want 1", file, old, n)
	}
	r.write(file, strings.Replace(src, old, new, 1))
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func (r *repo) selection() Result {
	r.t.Helper()
	res, err := Select(r.t.Context(), r.dir, r.m, "HEAD", []string{"./..."})
	if err != nil {
		r.t.Fatal(err)
	}
	return res
}

func keysOf(res Result) map[string]bool {
	set := map[string]bool{}
	for _, c := range res.Tests {
		set[c.Package+"."+c.Name] = true
	}
	return set
}

func sortedKeys(set map[string]bool) []string {
	var out []string
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestSelectionProofs(t *testing.T) {
	cases := []struct {
		name string
		edit func(*repo)
		want []string
	}{
		{
			name: "covered body line selects only covering tests",
			edit: func(r *repo) { r.replace("core/core.go", "return n * 3", "return 3 * n") },
			want: []string{corePkg + ".TestTriple", appPkg + ".TestArea"},
		},
		{
			name: "package var in core selects every dependent test",
			edit: func(r *repo) { r.replace("core/core.go", "var Scale = 2", "var Scale = 3") },
			want: allFixtureTests,
		},
		{
			name: "package var in app selects only app tests",
			edit: func(r *repo) { r.replace("app/app.go", "var Offset = 1", "var Offset = 2") },
			want: []string{appPkg + ".TestVolume", appPkg + ".TestArea"},
		},
		{
			name: "new file selects every dependent test",
			edit: func(r *repo) { r.write("core/extra.go", "package core\n\nfunc Extra() int {\n\treturn 7\n}\n") },
			want: allFixtureTests,
		},
		{
			name: "go.mod change selects everything",
			edit: func(r *repo) { r.replace("go.mod", "go 1.21", "go 1.22") },
			want: allFixtureTests,
		},
		{
			name: "test file change selects its package tests",
			edit: func(r *repo) { r.replace("core/core_test.go", "Double(2); got != 4", "Double(1 * 2); got != 4") },
			want: []string{corePkg + ".TestDouble", corePkg + ".TestTriple", corePkg + ".TestQuad"},
		},
		{
			name: "stale map after a commit is conservative",
			edit: func(r *repo) {
				r.replace("core/core.go", "return n * 3", "return 3 * n")
				r.commit("change")
			},
			want: allFixtureTests,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRepo(t)
			c.edit(r)
			got := sortedKeys(keysOf(r.selection()))
			want := slices.Clone(c.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("selected %v, want %v", got, want)
			}
		})
	}
}

func TestSelectionReasonsNameTheChange(t *testing.T) {
	r := newRepo(t)
	r.replace("core/core.go", "var Scale = 2", "var Scale = 3")
	for _, c := range r.selection().Tests {
		if len(c.Reasons) == 0 {
			t.Fatalf("%s.%s selected without reason", c.Package, c.Name)
		}
	}
}

func TestMutantsNeverMissAFailure(t *testing.T) {
	mutants := []struct{ file, fn string }{
		{"core/core.go", "Double"},
		{"core/core.go", "Triple"},
		{"core/core.go", "Quad"},
		{"app/app.go", "Volume"},
		{"app/app.go", "Area"},
	}
	r := newRepo(t)
	for _, mu := range mutants {
		t.Run(mu.fn, func(t *testing.T) {
			orig := r.read(mu.file)
			r.write(mu.file, zeroBody(t, orig, mu.fn))
			defer r.write(mu.file, orig)
			full := goTestFailures(t, r.dir, "./...")
			if len(full) == 0 {
				t.Fatalf("mutant of %s fails no test: the fixture cannot catch it", mu.fn)
			}
			res := r.selection()
			sel := keysOf(res)
			ran := map[string]bool{}
			for pkg, names := range groupByPackage(res) {
				pattern := "^(" + strings.Join(names, "|") + ")$"
				for k := range goTestFailures(t, r.dir, "-run", pattern, pkg) {
					ran[k] = true
				}
			}
			for k := range full {
				if !sel[k] {
					t.Errorf("selection missed failing test %s", k)
				}
				if !ran[k] {
					t.Errorf("selected run missed failing test %s", k)
				}
			}
		})
	}
}

func zeroBody(t *testing.T, src, fn string) string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "fixture.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn {
			continue
		}
		start := fset.Position(fd.Body.Lbrace).Offset
		end := fset.Position(fd.Body.Rbrace).Offset + 1
		return src[:start] + "{ return 0 }" + src[end:]
	}
	t.Fatalf("function %s not found", fn)
	return ""
}

func groupByPackage(res Result) map[string][]string {
	out := map[string][]string{}
	for _, c := range res.Tests {
		out[c.Package] = append(out[c.Package], c.Name)
	}
	return out
}

func goTestFailures(t *testing.T, dir string, args ...string) map[string]bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"test", "-json", "-count=1"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	failing := map[string]bool{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var ev struct{ Action, Package, Test string }
		if err := dec.Decode(&ev); err != nil {
			t.Fatalf("go test output: %v\n%s", err, out)
		}
		if ev.Action == "fail" && ev.Test != "" {
			failing[ev.Package+"."+ev.Test] = true
		}
	}
	return failing
}

func TestFixtureSourcesAreRecordedAsDigests(t *testing.T) {
	r := newRepo(t)
	for _, name := range []string{"core/core.go", "app/app.go", "go.mod"} {
		if _, ok := r.m.Digests[name]; !ok {
			t.Fatalf("digest of %s missing from map: %s", name, fmt.Sprint(r.m.Digests))
		}
	}
	if _, ok := r.m.Digests["core/core_test.go"]; ok {
		t.Fatal("test file digested; only non-test sources are tracked")
	}
}
