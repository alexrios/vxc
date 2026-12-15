package typed_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typed"
)

type moduleDeps struct{}

func (moduleDeps) Load(ctx context.Context, dir string, patterns []string) (typed.Env, []*typed.Package, error) {
	env, pkgs, err := typed.GoList{}.Load(ctx, dir, patterns)
	env.ModCache = dir
	for _, p := range pkgs {
		if p.Module != nil && p.DepOnly {
			p.Module = &typed.Module{Path: p.Path(), Version: "v1.0.0", Dir: p.Dir, GoVersion: p.Module.GoVersion}
		}
	}
	return env, pkgs, err
}

const printfCall = "package a\n\nimport \"example.com/m/dep\"\n\nfunc F() { dep.Std.Logf(\"%d\", \"x\") }\n"

var unreferencedWrappers = []struct {
	name, version string
	files         map[string]string
}{
	{"an interface method, by a conversion in an unreached function", "1.26", map[string]string{
		"dep/dep.go": "package dep\n\nimport \"fmt\"\n\ntype Logger interface{ Logf(format string, args ...any) }\n\ntype impl struct{}\n\nfunc (impl) Logf(format string, args ...any) { fmt.Printf(format, args...) }\n\nvar Std Logger\n\nfunc Setup() { Std = impl{} }\n",
		"a/a.go":     printfCall,
	}},
	{"an interface method, implemented in another package", "1.26", map[string]string{
		"sink/sink.go": "package sink\n\nimport \"fmt\"\n\ntype Sink struct{}\n\nfunc Open() *Sink { return &Sink{} }\n\nfunc (*Sink) Logf(format string, args ...any) { write(format, args...) }\n\nfunc write(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"dep/dep.go":   "package dep\n\nimport \"example.com/m/sink\"\n\ntype Logger interface{ Logf(format string, args ...any) }\n\nvar Std Logger\n\nfunc Setup() { Std = sink.Open() }\n",
		"a/a.go":       printfCall,
	}},
	{"an embedded interface method declared in a file at an older version", "1.26", map[string]string{
		"dep/base.go": "//go:build go1.22\n\npackage dep\n\ntype Base interface{ Logf(format string, args ...any) }\n",
		"dep/dep.go":  "package dep\n\nimport \"fmt\"\n\ntype Logger interface{ Base }\n\ntype impl struct{}\n\nfunc (impl) Logf(format string, args ...any) { fmt.Printf(format, args...) }\n\nvar Std Logger\n\nfunc Setup() { Std = impl{} }\n",
		"a/a.go":      printfCall,
	}},
	{"an interface method in a file a build constraint moves to go 1.26", "1.22", map[string]string{
		"dep/dep.go": "//go:build go1.26\n\npackage dep\n\nimport \"fmt\"\n\ntype Logger interface{ Logf(format string, args ...any) }\n\ntype impl struct{}\n\nfunc (impl) Logf(format string, args ...any) { fmt.Printf(format, args...) }\n\nvar Std Logger\n\nfunc Setup() { Std = impl{} }\n",
		"a/a.go":     printfCall,
	}},
	{"a function variable", "1.22", map[string]string{
		"dep/dep.go": "package dep\n\nimport \"fmt\"\n\nvar Logf func(format string, args ...any)\n\nfunc Setup() { Logf = func(format string, args ...any) { fmt.Printf(format, args...) } }\n",
		"a/a.go":     "package a\n\nimport \"example.com/m/dep\"\n\nfunc F() { dep.Logf(\"%d\", \"x\") }\n",
	}},
	{"a field", "1.22", map[string]string{
		"dep/dep.go": "package dep\n\nimport \"fmt\"\n\ntype T struct{ Logf func(format string, args ...any) }\n\nvar Std T\n\nfunc Setup() { Std.Logf = func(format string, args ...any) { fmt.Printf(format, args...) } }\n",
		"a/a.go":     printfCall,
	}},
	{"a function variable, through a method of an unnamed type", "1.22", map[string]string{
		"dep/dep.go": "package dep\n\nimport \"fmt\"\n\nvar Logf func(format string, args ...any)\n\ntype setup struct{}\n\nfunc (setup) run() { Logf = func(format string, args ...any) { emit(format, args...) } }\n\nfunc emit(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"a/a.go":     "package a\n\nimport \"example.com/m/dep\"\n\nfunc F() { dep.Logf(\"%d\", \"x\") }\n",
	}},
	{"a function variable, in a generic function", "1.22", map[string]string{
		"dep/dep.go": "package dep\n\nimport \"fmt\"\n\nvar Logf func(format string, args ...any)\n\nfunc Setup[T any]() { Logf = func(format string, args ...any) { emit(format, args...) } }\n\nfunc emit(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"a/a.go":     "package a\n\nimport \"example.com/m/dep\"\n\nfunc F() { dep.Logf(\"%d\", \"x\") }\n",
	}},
	{"a function variable, in a literal of another variable", "1.22", map[string]string{
		"dep/dep.go": "package dep\n\nimport \"fmt\"\n\nvar Logf func(format string, args ...any)\n\nvar ready = func() bool { Logf = func(format string, args ...any) { emit(format, args...) }; return true }()\n\nfunc emit(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"a/a.go":     "package a\n\nimport \"example.com/m/dep\"\n\nfunc F() { dep.Logf(\"%d\", \"x\") }\n",
	}},
}

func TestAPrintWrapperNoReferenceLeadsToIsStillFound(t *testing.T) {
	for _, c := range unreferencedWrappers {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo "+c.version+"\n")
			for name, src := range c.files {
				writeFile(t, filepath.Join(dir, name), src)
			}
			for _, l := range []struct {
				name   string
				loader typed.Loader
			}{{"module cache", moduleDeps{}}, {"same module", typed.GoList{}}} {
				as, err := typed.Select([]string{"printf"})
				if err != nil {
					t.Fatal(err)
				}
				store := cache.NewMemory()
				for _, run := range []string{"cold", "warm"} {
					res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./a"}, Analyzers: as, Loader: l.loader, Store: store, Workers: 2, Version: "v1", Levers: typed.AllLevers()})
					if err != nil || len(res.Errors) > 0 {
						t.Fatalf("%s, %s: %v %v", l.name, run, err, res.Errors)
					}
					if len(res.Findings) != 1 || !strings.Contains(res.Findings[0].Message, "Logf format %d has arg \"x\" of wrong type string") {
						t.Errorf("%s, %s: findings %v, want the one go vet reports", l.name, run, res.Findings)
					}
				}
			}
		})
	}
}
