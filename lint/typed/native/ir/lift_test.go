package ir

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
	"time"
)

func TestInsertBeforeAllocatesTheMapOnFirstWriteOnly(t *testing.T) {
	var w liftInstructions
	if w.insertInstructions != nil {
		t.Fatal("zero value must not hold a map")
	}
	first, second, third := &Alloc{}, &Alloc{}, &Alloc{}
	anchor := &Alloc{}
	w.insertBefore(anchor, first)
	w.insertBefore(anchor, second, third)
	got := w.insertInstructions[anchor]
	if len(got) != 3 || got[0] != Instruction(first) || got[1] != Instruction(second) || got[2] != Instruction(third) {
		t.Fatalf("insertions = %v, want the three in call order", got)
	}
}

func buildBranchy(t *testing.T, branches int) *Function {
	t.Helper()
	var src strings.Builder
	src.WriteString("package p\n\nfunc F(a int) int {\n\ts := 0\n")
	for range branches {
		src.WriteString("\tif a > s {\n\t\ts++\n\t}\n")
	}
	src.WriteString("\treturn s\n}\n")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src.String(), 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Implicits:  make(map[ast.Node]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
		Scopes:     make(map[ast.Node]*types.Scope),
	}
	pkg, err := new(types.Config).Check("p", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	irpkg := NewProgram(fset, 0).CreatePackage(pkg, []*ast.File{file}, info, false)
	irpkg.Build()
	fn := irpkg.Func("F")
	if fn == nil {
		t.Fatal("no function F")
	}
	return fn
}

func TestLiftRemovesEveryLiftableAllocOfAFunctionWithManyBlocks(t *testing.T) {
	fn := buildBranchy(t, 150)
	if len(fn.Blocks) < 150 {
		t.Fatalf("F has %d blocks, want at least 150", len(fn.Blocks))
	}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if _, ok := instr.(*Alloc); ok {
				t.Fatalf("alloc %v survived lifting in block %d", instr, b.Index)
			}
		}
	}
}

func TestLiftAllocationsDoNotGrowWithTheBlockCount(t *testing.T) {
	fn := buildBranchy(t, 150)
	got := testing.AllocsPerRun(20, func() { lift(fn) })
	if limit := float64(len(fn.Blocks)) / 4; got >= limit {
		t.Fatalf("lift of a function with %d blocks and nothing to lift made %.0f allocations, want fewer than %.0f", len(fn.Blocks), got, limit)
	}
}

func TestRenameLargeNestedComposite(t *testing.T) {
	const n = 1 << 17
	f := new(Function)
	f.currentBlock = f.newBasicBlock("entry")
	value := emitLoad(f, &Global{typ: types.NewPointer(types.Typ[types.Int])}, nil)
	a := emitLocal(f, types.Typ[types.Int], nil, "a")
	b := emitLocal(f, types.Typ[types.Int], nil, "b")
	b.index = 1
	f.emit(&Store{Addr: a, Val: value}, nil)
	x := emitLoad(f, a, nil)
	f.emit(&Store{Addr: b, Val: x}, nil)

	inner := &CompositeValue{Values: make([]Value, n)}
	for i := 0; i < n; i += 2 {
		inner.Values[i] = emitLoad(f, b, nil)
		inner.Values[i+1] = x
	}
	f.emit(inner, nil)
	outer := &CompositeValue{Values: []Value{x, inner, x}}
	f.emit(outer, nil)
	buildReferrers(f)

	done := make(chan struct{})
	go func() {
		rename(f.Blocks[0], make([]Value, 2), make(BlockMap[[]newPhi], 1))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("renaming a %d-element literal timed out", n)
	}

	if outer.Values[0] != value || outer.Values[1] != inner || outer.Values[2] != value {
		t.Fatal("wrong outer operands")
	}
	for i, v := range inner.Values {
		if v != value {
			t.Fatalf("wrong inner operand at %d", i)
		}
	}
	refs := *value.Referrers()
	if len(refs) != n+2 {
		t.Fatalf("got %d referrers, want %d", len(refs), n+2)
	}
	for i, ref := range refs {
		want := inner
		if i == n/2 || i == n/2+1 {
			want = outer
		}
		if ref != want {
			t.Fatalf("wrong referrer at %d", i)
		}
	}
}
