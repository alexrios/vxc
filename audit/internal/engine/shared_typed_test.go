package engine

import (
	"go/ast"
	"sync"
	"testing"
)

func TestCollectIsSafeWhenWorkersShareATypedPackage(t *testing.T) {
	src := []byte("package p\n\ntype D int\n\nfunc f(a D, m map[string]D) D {\n\tb := a*2 + 3\n\tif b > 4 {\n\t\tb -= m[\"x\"] / 5\n\t}\n\treturn b + 7\n}\n")
	for range 20 {
		typed, err := TypeCheck("p", map[string][]byte{"p.go": src})
		if err != nil {
			t.Fatal(err)
		}
		ops, err := ParseOperators("all")
		if err != nil {
			t.Fatal(err)
		}
		fn := typed.Files["p.go"].Decls[1].(*ast.FuncDecl)
		var wg sync.WaitGroup
		n := make([]int, 8)
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s, _ := Collect(typed.Fset, src, fn.Body, Config{Ops: ops, Typed: typed, File: "p.go", Signature: fn.Type})
				n[i] = len(s)
			}()
		}
		wg.Wait()
		for _, k := range n {
			if k == 0 || k != n[0] {
				t.Fatalf("sites %v", n)
			}
		}
	}
}
