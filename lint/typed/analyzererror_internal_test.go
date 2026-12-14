package typed

import (
	"go/types"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestARewritingAnalyzerRunsAloneOnItsPackage(t *testing.T) {
	t.Parallel()
	shared := 0
	pkg := types.NewPackage("example.com/p", "p")
	rewrite := &analysis.Analyzer{Name: "errorlint", Run: func(*analysis.Pass) (any, error) {
		shared++
		return nil, nil
	}}
	read := &analysis.Analyzer{Name: "reader", Run: func(*analysis.Pass) (any, error) {
		_ = shared
		return nil, nil
	}}
	var wg sync.WaitGroup
	for range 64 {
		for _, a := range []*analysis.Analyzer{rewrite, read} {
			wg.Go(func() {
				if _, err := runPass(a, &analysis.Pass{Pkg: pkg}); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	if shared != 64 {
		t.Fatalf("the rewriting analyzer ran %d times, want 64", shared)
	}
}

func TestPackageSyntaxLocksAreReleased(t *testing.T) {
	pkg := types.NewPackage("example.com/released", "released")
	for _, name := range []string{"errorlint", "reader"} {
		a := &analysis.Analyzer{Name: name, Run: func(*analysis.Pass) (any, error) { return nil, nil }}
		if _, err := runPass(a, &analysis.Pass{Pkg: pkg}); err != nil {
			t.Fatal(err)
		}
	}
	syntaxLocksMu.Lock()
	_, held := syntaxLocks[pkg]
	syntaxLocksMu.Unlock()
	if held {
		t.Fatal("the syntax lock of a package outlives its passes, keeping the package and its types alive")
	}
}
