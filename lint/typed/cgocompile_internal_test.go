package typed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCgoCompilationDoesNotRequestTestsOfPlainDependencies(t *testing.T) {
	c := &recordedCgoCompiler{}
	root, variant, dependency, externalTarget := &Package{ID: "example.com/root", CgoFiles: []string{"c.go"}},
		&Package{ID: "example.com/root [example.com/root.test]", ForTest: "example.com/root", CgoFiles: []string{"c.go"}},
		&Package{ID: "example.com/dependency", CgoFiles: []string{"c.go"}, DepOnly: true},
		&Package{ID: "example.com/external", CgoFiles: []string{"c.go"}, DepOnly: true}
	g := &graph{opts: Options{Loader: c}, nodes: []*node{
		{pkg: root, root: true, mode: modeFull},
		{pkg: variant, root: true, mode: modeFull},
		{pkg: dependency, mode: modeFacts},
		{pkg: externalTarget, mode: modeFacts},
		{pkg: &Package{ID: "example.com/external_test [example.com/external.test]", ForTest: externalTarget.ID}, root: true, mode: modeFull},
	}}
	if errs, err := g.compileCgo(t.Context()); len(errs) > 0 || err != nil {
		t.Fatal(errs, err)
	}
	if want := []string{root.ID, externalTarget.ID}; !slices.Equal(c.withTests, want) {
		t.Errorf("go list -test got %v, want %v", c.withTests, want)
	}
	if want := []string{dependency.ID}; !slices.Equal(c.withoutTests, want) {
		t.Errorf("go list without -test got %v, want %v", c.withoutTests, want)
	}
	for _, p := range []*Package{root, variant, dependency, externalTarget} {
		if !slices.Equal(p.Compiled, []string{p.ID + ".go"}) {
			t.Errorf("%s compiled files %v", p.ID, p.Compiled)
		}
	}
}

func TestCgoDependencyCompilerErrorDoesNotHideFailureOfMixedGraph(t *testing.T) {
	sentinel := errors.New("compiler invocation failed")
	c := &recordedCgoCompiler{depErr: sentinel}
	g := &graph{opts: Options{Loader: c}, nodes: []*node{
		{pkg: &Package{ID: "example.com/root", CgoFiles: []string{"c.go"}}, root: true, mode: modeFull},
		{pkg: &Package{ID: "example.com/dep", CgoFiles: []string{"c.go"}, DepOnly: true}, mode: modeFacts},
	}}
	if errs, err := g.compileCgo(t.Context()); err != nil || len(errs) != 1 || !errors.Is(errs[0], sentinel) {
		t.Errorf("compiler errors %v, want %v", errs, sentinel)
	}
}

func TestLazyStandardCgoOnlyRequestsTestsForTestedPaths(t *testing.T) {
	for _, tc := range []struct {
		name, forTest string
		root          bool
		withTests     bool
	}{
		{name: "plain dependency"},
		{name: "unrelated variant", forTest: "example.com/other"},
		{name: "external test variant", forTest: "net", withTests: true},
		{name: "explicit target", root: true, withTests: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedCgoCompiler{}
			dep := &node{pkg: &Package{ID: "net", Standard: true, DepOnly: !tc.root, CgoFiles: []string{"c.go"}}, mode: modeFacts, root: tc.root}
			g := &graph{opts: Options{Loader: c}, nodes: []*node{dep}}
			if tc.forTest != "" {
				g.nodes = append(g.nodes, &node{pkg: &Package{ID: tc.forTest + "_test", ForTest: tc.forTest}, root: true, mode: modeFull})
			}
			if errs, err := g.compileCgo(t.Context()); len(errs) > 0 || err != nil {
				t.Fatal(errs, err)
			}
			if len(c.withTests)+len(c.withoutTests) != 0 {
				t.Fatal("the standard dependency was compiled before it was needed")
			}
			if !g.compileStd(t.Context(), dep) || !slices.Equal(dep.pkg.Compiled, []string{"net.go"}) {
				t.Fatalf("compiled files: %v", dep.pkg.Compiled)
			}
			if tc.withTests {
				if !slices.Equal(c.withTests, []string{"net"}) || len(c.withoutTests) != 0 {
					t.Fatalf("tested path compiled with tests %v, without tests %v", c.withTests, c.withoutTests)
				}
			} else if !slices.Equal(c.withoutTests, []string{"net"}) || len(c.withTests) != 0 {
				t.Fatalf("plain dependency compiled with tests %v, without tests %v", c.withTests, c.withoutTests)
			}
		})
	}
}

func TestLazyStandardCgoPreprocessOmitsExport(t *testing.T) {
	for _, tc := range []struct {
		name    string
		forTest string
		tests   bool
	}{
		{name: "plain dependency"},
		{name: "tested path", forTest: "net", tests: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			if err := os.WriteFile(filepath.Join(dir, "go"), []byte(`#!/bin/sh
echo "$@" >>calls
printf '%s\n' '{"ImportPath":"net","Dir":".","CompiledGoFiles":["net.go"]}'
`), 0o755); err != nil {
				t.Fatal(err)
			}
			dep := &node{pkg: &Package{ID: "net", Standard: true, DepOnly: true, CgoFiles: []string{"c.go"}}, mode: modeFacts}
			g := &graph{opts: Options{Dir: dir, Loader: CachedList{List: GoList{}}}, nodes: []*node{dep}}
			if tc.forTest != "" {
				g.nodes = append(g.nodes, &node{pkg: &Package{ID: tc.forTest + "_test", ForTest: tc.forTest}, root: true, mode: modeFull})
			}
			if errs, err := g.compileCgo(t.Context()); len(errs) > 0 || err != nil {
				t.Fatal(errs, err)
			}
			if !g.compileStd(t.Context(), dep) || !slices.Equal(dep.pkg.Compiled, []string{"net.go"}) {
				t.Fatalf("compiled files: %v", dep.pkg.Compiled)
			}
			data, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(calls) != 1 || strings.Contains(calls[0], " -export ") {
				t.Fatalf("go list calls %q", calls)
			}
			if got := strings.Contains(calls[0], " -test "); got != tc.tests {
				t.Fatalf("go list -test = %v, want %v in %q", got, tc.tests, calls[0])
			}
		})
	}
}

func TestGoListCgoPreprocessNeverRequestsExport(t *testing.T) {
	for _, tc := range []struct {
		name    string
		compile func(GoList, context.Context, string, []string) (map[string][]string, error)
		tests   bool
	}{
		{name: "with tests", compile: GoList.Compile, tests: true},
		{name: "without tests", compile: GoList.CompileWithoutTests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			if err := os.WriteFile(filepath.Join(dir, "go"), []byte(`#!/bin/sh
echo "$@" >>calls
printf '%s\n' '{"ImportPath":"example.com/cgo","Dir":".","CompiledGoFiles":["c.go"]}'
`), 0o755); err != nil {
				t.Fatal(err)
			}
			out, err := tc.compile(GoList{}, t.Context(), dir, []string{"example.com/cgo"})
			if err != nil || !slices.Equal(out["example.com/cgo"], []string{"c.go"}) {
				t.Fatalf("compiled %v, err %v", out, err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(calls) != 1 || strings.Contains(calls[0], " -export ") {
				t.Fatalf("go list calls %q", calls)
			}
			if got := strings.Contains(calls[0], " -test "); got != tc.tests {
				t.Fatalf("go list -test = %v, want %v in %q", got, tc.tests, calls[0])
			}
		})
	}
}

type recordedCgoCompiler struct {
	withTests, withoutTests []string
	depErr                  error
}

func (c *recordedCgoCompiler) Load(context.Context, string, []string) (Env, []*Package, error) {
	panic("test only compiles")
}

func (c *recordedCgoCompiler) Compile(_ context.Context, _ string, paths []string) (map[string][]string, error) {
	c.withTests = slices.Clone(paths)
	out := map[string][]string{}
	for _, path := range paths {
		variant := path + " [" + path + ".test]"
		out[path] = []string{path + ".go"}
		out[variant] = []string{variant + ".go"}
	}
	return out, nil
}

func (c *recordedCgoCompiler) CompileStandard(ctx context.Context, dir string, paths []string, tests bool) (map[string][]string, error) {
	if tests {
		return c.Compile(ctx, dir, paths)
	}
	return c.CompileWithoutTests(ctx, dir, paths)
}

func (c *recordedCgoCompiler) CompileWithoutTests(_ context.Context, _ string, paths []string) (map[string][]string, error) {
	c.withoutTests = slices.Clone(paths)
	if c.depErr != nil {
		return nil, c.depErr
	}
	out := map[string][]string{}
	for _, path := range paths {
		out[path] = []string{path + ".go"}
	}
	return out, nil
}

func TestCgoDependencyFallbackDistinguishesFatalGoErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		fatal bool
	}{
		{"compiler unavailable", errors.New("compiler unavailable"), false},
		{"go list failed", &goFailureError{verb: "list", status: errors.New("exit status 1")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedCgoCompiler{depErr: tc.err}
			g := &graph{opts: Options{Loader: c}, nodes: []*node{
				{pkg: &Package{ID: "example.com/dep", CgoFiles: []string{"c.go"}, DepOnly: true}, mode: modeFacts},
			}}
			errs, err := g.compileCgo(t.Context())
			if len(errs) != 0 || (err != nil) != tc.fatal || g.uncompiled == tc.fatal {
				t.Fatalf("errors %v, fatal %v, fallback %t", errs, err, g.uncompiled)
			}
		})
	}
}
