package typed

import (
	"fmt"
	"go/types"
	"runtime/debug"
	"sync"

	"github.com/versatile-sh/vxc/lint/typedapi"
	"github.com/versatile-sh/vxc/tools/staticcheck/config"
	"golang.org/x/tools/go/analysis"
)

// AnalyzerError is an analyzer that panicked or returned an error on one package; the other analyzers still report.
type AnalyzerError struct {
	Package  string
	Analyzer string
	Err      error
}

// Error names the package, the analyzer and the failure, with the stack of a panic.
func (e *AnalyzerError) Error() string { return e.Package + ": " + e.Analyzer + ": " + e.Err.Error() }

// Unwrap returns the failure of the analyzer.
func (e *AnalyzerError) Unwrap() error { return e.Err }

func (g *graph) runAnalyzer(a *analysis.Analyzer, pass *analysis.Pass) (any, error) {
	if a == config.Analyzer && g.opts.Staticcheck != nil {
		return g.opts.Staticcheck, nil
	}
	return runPass(a, pass)
}

var syntaxRewriters = map[string]bool{"errorlint": true}

type syntaxLock struct {
	mu    sync.RWMutex
	users int
}

var (
	syntaxLocksMu sync.Mutex
	syntaxLocks   = map[*types.Package]*syntaxLock{}
)

func lockSyntax(pkg *types.Package, write bool) func() {
	syntaxLocksMu.Lock()
	l := syntaxLocks[pkg]
	if l == nil {
		l = &syntaxLock{}
		syntaxLocks[pkg] = l
	}
	l.users++
	syntaxLocksMu.Unlock()
	if write {
		l.mu.Lock()
	} else {
		l.mu.RLock()
	}
	return func() {
		if write {
			l.mu.Unlock()
		} else {
			l.mu.RUnlock()
		}
		syntaxLocksMu.Lock()
		if l.users--; l.users == 0 {
			delete(syntaxLocks, pkg)
		}
		syntaxLocksMu.Unlock()
	}
}

func runPass(a *analysis.Analyzer, pass *analysis.Pass) (res any, err error) {
	if pass.Pkg != nil {
		defer lockSyntax(pass.Pkg, syntaxRewriters[a.Name])()
	}
	defer func() {
		if r := recover(); r != nil {
			err = &typedapi.AnalyzerPanicError{Analyzer: a.Name, Message: fmt.Sprint(r), Stack: string(debug.Stack())}
		}
	}()
	return a.Run(pass)
}
