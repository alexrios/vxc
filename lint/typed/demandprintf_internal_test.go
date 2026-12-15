package typed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAPrintfDemandBringsInBodiesOnlyWhenItsMethodOrVariableIsNamed(t *testing.T) {
	const dep = "package dep\n\nimport \"fmt\"\n\ntype Logger interface{ Logf(format string, args ...any) }\n\ntype impl struct{}\n\nfunc (impl) Logf(format string, args ...any) { fmt.Printf(format, args...) }\n\nvar Std Logger\n\nvar Trace func(format string, args ...any)\n\nfunc SetStd() { Std = impl{} }\n\nfunc SetTrace() { Trace = func(format string, args ...any) {} }\n\nfunc Used() {}\n"
	for _, c := range []struct {
		name, version, call string
		std, trace          bool
	}{
		{"neither", "1.26", "Used()", false, false},
		{"the method", "1.26", "Std.Logf(\"\")", true, true},
		{"the method before go 1.26", "1.25", "Std.Logf(\"\")", false, false},
		{"the variable", "1.26", "Trace(\"\")", false, true},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "dep.go"), []byte(dep), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "root.go"), []byte("package root\n\nimport \"dep\"\n\nfunc F() { dep."+c.call+" }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		g := &graph{env: Env{ModCache: dir}}
		mod := &Module{Path: "dep", Version: "v1.0.0", GoVersion: c.version}
		g.nodes = []*node{
			{g: g, mode: modeFacts, pkg: &Package{ID: "dep", Dir: filepath.Join(dir, "."), GoFiles: []string{"dep.go"}, DepOnly: true, Module: mod}},
			{g: g, root: true, mode: modeFacts, pkg: &Package{ID: "root", Dir: dir, GoFiles: []string{"root.go"}}},
		}
		g.planDemand(1)
		want := g.want.set()
		if want == nil {
			t.Fatalf("%s: no demand plan", c.name)
		}
		if want["SetStd"] != c.std || want["SetTrace"] != c.trace {
			t.Errorf("%s: SetStd %v, SetTrace %v, want %v, %v", c.name, want["SetStd"], want["SetTrace"], c.std, c.trace)
		}
	}
}
