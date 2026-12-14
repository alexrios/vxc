package engine

import (
	"go/ast"
	"strings"
	"testing"
)

func TestParseOperators(t *testing.T) {
	set, err := ParseOperators("")
	if err != nil || set.Canonical() != "extreme" {
		t.Fatalf("default = %v, %v", set, err)
	}
	set, err = ParseOperators("logic, cond,cond")
	if err != nil || set.Canonical() != "cond,logic" {
		t.Fatalf("list = %v, %v", set.Canonical(), err)
	}
	set, err = ParseOperators("all")
	if err != nil || set.Canonical() != strings.Join(operatorOrder, ",") {
		t.Fatalf("all = %v, %v", set.Canonical(), err)
	}
	if _, err := ParseOperators("cond,nope"); err == nil {
		t.Fatal("want error")
	}
}

func TestOperatorRankFollowsOrder(t *testing.T) {
	if Rank(Extreme) != 0 || Rank(IncDec) != 5 || Rank(InvertNegatives) != 6 || Rank("nope") != len(operatorOrder) {
		t.Fatalf("ranks = %d %d %d", Rank(Extreme), Rank(IncDec), Rank("nope"))
	}
}

func TestZeroReturnKeepsBuiltinNewUnlessShadowed(t *testing.T) {
	cases := map[string]string{
		"func F(a int) (int, error) { return 0, nil }":        "return *new(int), *new(error)",
		"func F(new int) (int, error) { return 0, nil }":      "var (vxauditZero0 int; vxauditZero1 error); return vxauditZero0, vxauditZero1",
		"func F() (n int) { return }":                         "return",
		"func F() { }":                                        "return",
		"func F(strings string) strings.Builder { return b }": "",
		"func (strings Pkg) F() strings.Builder { return }":   "",
	}
	for src, want := range cases {
		typed, err := TypeCheck("fx", map[string][]byte{"a.go": []byte("package fx\n\n" + src + "\n")})
		if err != nil {
			t.Fatal(err)
		}
		fn := FindFunc(typed.Fset, typed.Files["a.go"], FuncName(typed.Fset, typed.Files["a.go"].Decls[0].(*ast.FuncDecl)))
		got, ok := ZeroReturn(typed.Fset, fn)
		if (want == "") == ok || got != want {
			t.Errorf("%s: got %q ok=%v, want %q", src, got, ok, want)
		}
	}
}
