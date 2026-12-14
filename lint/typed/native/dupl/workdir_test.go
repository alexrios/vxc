package dupl

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
)

const body = `
	total := 0
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			total += i * 3
		} else {
			total -= i
		}
	}
	return total
}
`

func TestDuplicateNamedRelativeToEachRunWorkdir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sub")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "a.go")
	b := filepath.Join(dir, "b.go")
	for name, fn := range map[string]string{a: "first", b: "second"} {
		if err := os.WriteFile(name, []byte("package p\n\nfunc "+fn+"(n int) int {"+body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for wd, want := range map[string]string{root: "sub/", dir: ""} {
		an, err := ConfigureAt(map[string]any{"threshold": 10}, wd)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				got := duplicates(t, an, a, b)
				if len(got) != 2 {
					t.Errorf("workdir %s: got %q, want two findings", wd, got)
					return
				}
				for _, msg := range got {
					if !strings.Contains(msg, "`"+want+"a.go:") && !strings.Contains(msg, "`"+want+"b.go:") {
						t.Errorf("workdir %s: %q does not name the other copy as %s", wd, msg, want+"a.go or "+want+"b.go")
						return
					}
					if want == "" && strings.Contains(msg, "sub/") {
						t.Errorf("workdir %s: %q names the copy relative to another workdir", wd, msg)
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

func duplicates(t *testing.T, a *analysis.Analyzer, names ...string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Error(err)
			return nil
		}
		files = append(files, f)
	}
	var out []string
	pass := &analysis.Pass{Analyzer: a, Fset: fset, Files: files, Report: func(d analysis.Diagnostic) { out = append(out, d.Message) }}
	if _, err := a.Run(pass); err != nil {
		t.Error(err)
	}
	return out
}
