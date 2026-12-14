package compat

import "testing"

func TestGorgonInlineIgnoreFollowsThePeer(t *testing.T) {
	src := []byte("package p\n\nfunc F(a int) int {\n\tx := a + 1 //gorgon:ignore arithmetic_flip\n\t//gorgon:ignore condition_negation:9\n\tif a < 1 {\n\t}\n\t//gorgon:ignore arithmetic_flip condition_negation\n\ty := a - 1\n\treturn x + y\n}\n")
	d := ParseDirectives(src, FlavorGorgon)
	cases := []struct {
		line, col int
		class     string
		want      bool
	}{
		{4, 7, "arith", false},
		{5, 7, "arith", true},
		{6, 9, "cond", true},
		{6, 10, "cond", false},
		{6, 9, "arith", false},
		{9, 7, "arith", false},
		{9, 7, "cond", false},
	}
	for _, c := range cases {
		if got := d.SuppressedAt(c.line, c.col, c.class); got != c.want {
			t.Errorf("line %d col %d %s: %v, want %v", c.line, c.col, c.class, got, c.want)
		}
	}
	all := ParseDirectives([]byte("package p\n\n//gorgon:ignore\nvar x = 1 + 2\n"), FlavorGorgon)
	if !all.SuppressedAt(4, 11, "arith") || !all.SuppressedAt(4, 1, "cond") || all.SuppressedAt(5, 1, "arith") {
		t.Fatalf("bare ignore rules = %+v", all.rules)
	}
}
