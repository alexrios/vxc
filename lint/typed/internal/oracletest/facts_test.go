package oracletest

import (
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestTheOracleCatchesAWrongFact(t *testing.T) {
	t.Parallel()
	if !Selected(t, "SA1019") {
		t.Log("-oracle.rules leaves SA1019 out")
		return
	}
	f := Fixture{Set: "extra", Check: "SA1019", Version: "go1.21", Dir: Testdata("extra", "SA1019", "go1.21")}
	p := slices.IndexFunc(Ported(), func(p Pair) bool { return p.Want.Name == "SA1019" })
	right := Ported()[p]
	wrong := right
	wrong.Facts = func(pass *analysis.Pass) (hosted, native []string) {
		hosted, native = right.Facts(pass)
		return hosted, native[min(1, len(native)):]
	}
	if v := f.Compare(t, []Pair{right})["SA1019"]; v.Facts == 0 || len(v.Diffs) != 0 {
		t.Fatalf("the right facts: %d compared, %d differences", v.Facts, len(v.Diffs))
	}
	v := f.Compare(t, []Pair{wrong})["SA1019"]
	if len(v.Diffs) == 0 {
		t.Fatalf("a lost fact was not caught over %d facts", v.Facts)
	}
	t.Logf("%d facts compared, %d differences, first: %.200s", v.Facts, len(v.Diffs), v.Diffs[0])
}

func TestTheOracleCatchesAWrongFactOfTheIR(t *testing.T) {
	t.Parallel()
	for _, check := range []string{"SA4023", "SA4017", "SA5012"} {
		t.Run(check, func(t *testing.T) {
			t.Parallel()
			if !Selected(t, check) {
				t.Logf("-oracle.rules leaves %s out", check)
				return
			}
			f := Fixture{Set: "extra", Check: check, Version: "go1.21", Dir: Testdata("extra", check, "go1.21")}
			p := slices.IndexFunc(Ported(), func(p Pair) bool { return p.Want.Name == check })
			right := Ported()[p]
			wrong := right
			wrong.Facts = func(pass *analysis.Pass) (hosted, native []string) {
				hosted, native = right.Facts(pass)
				return hosted, native[min(1, len(native)):]
			}
			if v := f.Compare(t, []Pair{right})[check]; v.Facts == 0 || len(v.Diffs) != 0 {
				t.Fatalf("the right facts: %d compared, %d differences", v.Facts, len(v.Diffs))
			}
			v := f.Compare(t, []Pair{wrong})[check]
			if len(v.Diffs) == 0 {
				t.Fatalf("a lost fact was not caught over %d facts", v.Facts)
			}
			t.Logf("%d facts compared, %d differences, first: %.200s", v.Facts, len(v.Diffs), v.Diffs[0])
		})
	}
}
