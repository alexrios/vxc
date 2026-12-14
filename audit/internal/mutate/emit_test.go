package mutate

import (
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestEmitNameIsStablePerKeyAndDistinctAcrossKeys(t *testing.T) {
	a, b := EmitName("k1"), EmitName("k2")
	if a != EmitName("k1") || a == b || len(a) != 19 {
		t.Fatalf("names %q %q", a, b)
	}
}

func TestConstMutantRebuildsTheSourceOfAConstSite(t *testing.T) {
	src := "package demo\n\nconst N = 3\n"
	typed, err := engine.TypeCheck("demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	ops := engine.OpSet{engine.NumbersIncrementer: true}
	sites := engine.ConstNumbers(typed.Fset, []byte(src), typed.Files["demo.go"], "demo.go", typed, ops)
	if len(sites) != 1 {
		t.Fatalf("sites = %d", len(sites))
	}
	m := report.Mutant{Function: "const 3", Key: constKey("example.com/demo", "demo.go", sites[0])}
	got := constMutant(typed, ops, "example.com/demo", "demo.go", []byte(src), m)
	if string(got) != "package demo\n\nconst N = 4\n" {
		t.Fatalf("mutant = %q", got)
	}
}
