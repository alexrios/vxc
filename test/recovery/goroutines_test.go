package recovery_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func engineSources(t *testing.T) []string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", `{{if not .Standard}}{{.Dir}}{{"\n"}}{{end}}`, "github.com/versatile-sh/vxc/test/app")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps of the engine: %v", err)
	}
	var files []string
	for _, dir := range strings.Fields(string(out)) {
		slash := filepath.ToSlash(dir)
		if !strings.HasPrefix(dir, root+string(filepath.Separator)) || strings.HasSuffix(slash, "/test/recovery") {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if name := e.Name(); strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
				files = append(files, filepath.Join(dir, name))
			}
		}
	}
	if len(files) < 50 {
		t.Fatalf("only %d engine source files found, the dependency walk is broken", len(files))
	}
	return files
}

var recoveryIdents = map[string]bool{"recoverQuiet": true, "recoverReply": true, "recoverLog": true, "recoverAndRaise": true}

func goroutineBody(n ast.Node) (*ast.BlockStmt, bool, bool) {
	switch n := n.(type) {
	case *ast.GoStmt:
		lit, ok := n.Call.Fun.(*ast.FuncLit)
		if !ok {
			return nil, true, false
		}
		return lit.Body, true, true
	case *ast.CallExpr:
		sel, ok := n.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Go" || len(n.Args) != 1 {
			return nil, false, false
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == "recovery" {
			return nil, false, false
		}
		lit, ok := n.Args[0].(*ast.FuncLit)
		if !ok {
			return nil, true, false
		}
		return lit.Body, true, true
	}
	return nil, false, false
}

func calleeName(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func isRecoveryHelper(c *ast.CallExpr) (helper, signals bool) {
	name := calleeName(c)
	if recoveryIdents[name] {
		return true, true
	}
	switch name {
	case "Catch":
		return true, false
	case "Done":
		return len(c.Args) > 0, true
	}
	return false, false
}

func goroutineProblems(fset *token.FileSet, f *ast.File) []string {
	var problems []string
	ast.Inspect(f, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok && len(spec.Names) == 1 && spec.Names[0].Name == "startTracer" {
			return false
		}
		body, started, literal := goroutineBody(n)
		if !started {
			return true
		}
		at := fset.Position(n.Pos())
		if !literal || len(body.List) == 0 {
			problems = append(problems, at.String()+": starts a goroutine whose body is not a function literal that recovers its panic")
			return true
		}
		first, ok := body.List[0].(*ast.DeferStmt)
		if !ok {
			problems = append(problems, at.String()+": the first statement of the goroutine is not a deferred recovery helper")
			return true
		}
		helper, signals := isRecoveryHelper(first.Call)
		if !helper {
			problems = append(problems, at.String()+": the first deferred call is not Catch or Done of kit/safe or test/recovery")
			return true
		}
		if signals {
			return true
		}
		for _, st := range body.List[1:] {
			if d, ok := st.(*ast.DeferStmt); ok {
				problems = append(problems, fset.Position(d.Pos()).String()+": defers after Catch, so it runs before the panic is recorded; pass it to Done")
			}
		}
		return true
	})
	return problems
}

func TestEveryGoroutineReachableFromTheEngineRecoversItsPanic(t *testing.T) {
	for _, p := range engineSources(t) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range goroutineProblems(fset, f) {
			t.Error(problem)
		}
	}
}

func TestTheScanParsesEveryGOOSVariantOfAFile(t *testing.T) {
	var other, tagged bool
	for _, p := range engineSources(t) {
		other = other || strings.HasSuffix(p, "_darwin.go")
		tagged = tagged || strings.HasSuffix(p, "/live_on.go")
	}
	if !other || !tagged {
		t.Fatalf("the scan reads a darwin file %v and a file behind a build tag %v, want both", other, tagged)
	}
}

func problemsOf(t *testing.T, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "synthetic.go", "package p\n"+src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return goroutineProblems(fset, f)
}

func TestTheScanRejectsAGoroutineThatDoesNotRecordItsPanicBeforeSignalling(t *testing.T) {
	bad := map[string]string{
		"a bare wg.Done is not recovery":    "func f() { go func() { defer wg.Done(); work() }() }",
		"a bare close is not recovery":      "func f() { go func() { defer close(done); work() }() }",
		"no defer at all":                   "func f() { go func() { work() }() }",
		"a defer after Catch":               "func f() { go func() { defer g.Catch(); defer wg.Done(); work() }() }",
		"a bare wg.Done in a group spawn":   "func f() { wg.Go(func() { defer wg.Done(); work() }) }",
		"a goroutine that is not a literal": "func f() { go serve() }",
		"a group spawn of a named func":     "func f() { wg.Go(work) }",
		"recovery after other work":         "func f() { go func() { work(); defer g.Catch() }() }",
	}
	for name, src := range bad {
		if len(problemsOf(t, src)) == 0 {
			t.Errorf("%s: the scan accepted %s", name, src)
		}
	}
	good := map[string]string{
		"catch alone":          "func f() { go func() { defer g.Catch(); work() }() }",
		"catch then non defer": "func f() { go func() { defer recovery.Catch(ctx); work() }() }",
		"guard done":           "func f() { go func() { defer g.Done(wg.Done); defer tick.Stop(); work() }() }",
		"recovery done":        "func f() { wg.Go(func() { defer recovery.Done(ctx, func() { <-gate }); work() }) }",
	}
	for name, src := range good {
		if got := problemsOf(t, src); len(got) != 0 {
			t.Errorf("%s: the scan rejected %s: %v", name, src, got)
		}
	}
}
