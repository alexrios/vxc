package mutate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

const concurrencyPinReason = "exercises concurrency, which no mutant models: "

var (
	concurrencyWord = regexp.MustCompile(`[A-Z]+[a-z0-9]*|[a-z0-9]+`)
	concurrencyName = map[string]bool{
		"race": true, "races": true, "racy": true, "concurrent": true, "concurrently": true, "concurrency": true,
		"parallel": true, "deadlock": true, "deadlocks": true, "goroutine": true, "goroutines": true, "mutex": true,
		"reentrant": true, "reentrancy": true, "contention": true, "atomic": true, "threadsafe": true, "lock": true,
		"locks": true, "locking": true,
	}
	syncPackages = []string{"sync", "atomic"}
)

type testFunc struct {
	goroutine bool
	lock      bool
	calls     []string
}

func concurrencyNamed(name string) bool {
	for _, w := range concurrencyWord.FindAllString(name, -1) {
		if concurrencyName[strings.ToLower(w)] {
			return true
		}
	}
	return false
}

func concurrentTests(dir string, files []string) map[string]string {
	funcs := map[string]testFunc{}
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil {
				funcs[fn.Name.Name] = scanFunc(fn.Body)
			}
		}
	}
	out := map[string]string{}
	for name := range funcs {
		if !isTestName(name) {
			continue
		}
		reach := reachFunc(funcs, name, map[string]bool{})
		switch {
		case concurrencyNamed(name):
			out[name] = "its name says so"
		case reach.goroutine && reach.lock:
			out[name] = "it starts goroutines and takes locks"
		}
	}
	return out
}

func reachFunc(funcs map[string]testFunc, name string, seen map[string]bool) testFunc {
	if seen[name] {
		return testFunc{}
	}
	seen[name] = true
	fn := funcs[name]
	for _, callee := range fn.calls {
		if _, ok := funcs[callee]; !ok {
			continue
		}
		sub := reachFunc(funcs, callee, seen)
		fn.goroutine = fn.goroutine || sub.goroutine
		fn.lock = fn.lock || sub.lock
	}
	return fn
}

func scanFunc(body *ast.BlockStmt) testFunc {
	var fn testFunc
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			fn.goroutine = true
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && slices.Contains(syncPackages, id.Name) {
				fn.lock = true
			}
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok && !slices.Contains(fn.calls, id.Name) {
				fn.calls = append(fn.calls, id.Name)
			}
		}
		return true
	})
	return fn
}

func (p *pkgRun) concurrentTests() map[string]string {
	return concurrentTests(p.pkg.Dir, slices.Concat(p.pkg.TestGoFiles, p.pkg.XTestGoFiles))
}

func concurrencyPin(conc map[string]string, t report.TestResult) (string, bool) {
	why, ok := conc[t.Name]
	return why, ok && t.WallMS <= maxConcurrencyPinMS
}
