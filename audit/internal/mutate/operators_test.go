package mutate

import (
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

const exprSource = `package demo

const limit = 3

type Flag bool

func Cmp(a, b int) Flag { return a < b }

func Both(a, b int, s []int) bool { return a < len(s) && s[a] > b }

func Sum(a, b int) int { return a + b }

func Acc(a, b int) int {
	x := a * b
	return x
}

func Set(p *int, a, b int) {
	*p = a - b
}

func Name(a, b string) string { return a + b }

func Consts() int {
	const c = 1 < 2
	return 3 + 4
}

func Lit() func(int) bool {
	return func(x int) bool { return x > 1 }
}

func Arr() int {
	var a [limit]int
	return len(a)
}

func Gen[T int | float64](a, b T) T { return a + b }

func Zero(a int) int { return a * 0 }

func Guard(a, b, c int) int {
	x := a + 1
	return x + b + c
}

func Wide(a, b int) bool {
	return a ==
		b
}

func Self(x int) int {
	x := x + 1
	return x
}
`

var allOps = engine.OpSet{engine.Extreme: true, engine.Cond: true, engine.Boundary: true, engine.Arith: true, engine.Logic: true, engine.IncDec: true}

func rewriteWith(t *testing.T, src string, ops engine.OpSet) rewritten {
	t.Helper()
	typed, err := engine.TypeCheck("demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	rw, err := rewriteSource("example.com/demo", "demo.go", []byte(src), 1, rewriteConfig{ops: ops, typed: typed})
	if err != nil {
		t.Fatal(err)
	}
	return rw
}

func countBy(sites []site) map[string]int {
	out := map[string]int{}
	for _, s := range sites {
		out[s.Function+"/"+s.Operator]++
	}
	return out
}

func TestOperatorsRewrite(t *testing.T) {
	src := strings.Replace(exprSource, "x := x + 1", "y := x + 1\n\tx = y", 1)
	rw := rewriteWith(t, src, allOps)
	if _, err := parser.ParseFile(token.NewFileSet(), "demo.go", rw.Src, 0); err != nil {
		t.Fatalf("rewritten source does not parse: %v\n%s", err, rw.Src)
	}
	if got, want := strings.Count(string(rw.Src), "\n"), strings.Count(src, "\n"); got != want {
		t.Fatalf("line count = %d, want %d", got, want)
	}
	for i, s := range rw.Sites {
		if s.ID != i+1 {
			t.Fatalf("site %d has id %d", i, s.ID)
		}
	}
	got := countBy(rw.Sites)
	want := map[string]int{
		"Cmp/cond": 1, "Cmp/boundary": 1,
		"Both/cond": 2, "Both/boundary": 2, "Both/logic": 1,
		"Sum/arith": 1, "Consts/arith": 1, "Acc/arith": 1, "Set/arith": 1,
		"Guard/arith": 3, "Guard/extreme": 1, "Lit/cond": 1, "Lit/boundary": 1,
	}
	for key, n := range want {
		if got[key] != n {
			t.Errorf("%s = %d, want %d (all: %v)", key, got[key], n, got)
		}
	}
	for _, skipped := range []string{"Name/arith", "Consts/cond", "Arr/cond", "Gen/arith", "Zero/arith", "Wide/boundary", "Wide/logic"} {
		if got[skipped] != 0 {
			t.Errorf("%s was mutated: %v", skipped, got)
		}
	}
	if got["Wide/cond"] != 1 {
		t.Errorf("multi-line comparison should get a cond mutant: %v", got)
	}
}

func TestOperatorsOnlyRequested(t *testing.T) {
	for _, op := range []string{engine.Cond, engine.Boundary, engine.Arith, engine.Logic} {
		rw := rewriteWith(t, exprSource, engine.OpSet{op: true})
		if len(rw.Sites) == 0 {
			t.Errorf("%s: no sites", op)
		}
		for _, s := range rw.Sites {
			if s.Operator != op {
				t.Errorf("%s run produced %s", op, s.Operator)
			}
		}
	}
}

func TestOperatorsShowExpressions(t *testing.T) {
	rw := rewriteWith(t, exprSource, engine.OpSet{engine.Boundary: true, engine.Cond: true, engine.Arith: true, engine.Logic: true})
	seen := map[string]string{}
	for _, s := range rw.Sites {
		seen[s.Function+"/"+s.Operator+"/"+s.Original] = s.Replacement
	}
	for key, repl := range map[string]string{
		"Cmp/boundary/a < b":                "a <= b",
		"Cmp/cond/a < b":                    "!(a < b)",
		"Sum/arith/a + b":                   "a - b",
		"Acc/arith/a * b":                   "a / b",
		"Both/logic/a < len(s) && s[a] > b": "(a < len(s)) || (s[a] > b)",
	} {
		if seen[key] != repl {
			t.Errorf("%s -> %q, want %q (all: %v)", key, seen[key], repl, seen)
		}
	}
}

func TestOperatorsNestedSitesCompose(t *testing.T) {
	src := "package demo\n\nfunc F(a, b, c, d int) bool { return a < b && c < d || a == d }\n"
	rw := rewriteWith(t, src, allOps)
	if _, err := parser.ParseFile(token.NewFileSet(), "demo.go", rw.Src, 0); err != nil {
		t.Fatalf("does not parse: %v\n%s", err, rw.Src)
	}
	if got := strings.Count(string(rw.Src), "vxauditMutant() == "); got < len(rw.Sites) {
		t.Errorf("mutant guards = %d, sites = %d", got, len(rw.Sites))
	}
	for _, s := range rw.Sites {
		if !strings.Contains(string(rw.Src), "vxauditMutant() == "+strconv.Itoa(s.ID)) {
			t.Errorf("site %d has no guard", s.ID)
		}
	}
}

func TestOperatorKeysAreStable(t *testing.T) {
	keys := func(src string) map[string]string {
		out := map[string]string{}
		for _, s := range rewriteWith(t, src, allOps).Sites {
			out[s.Function+"/"+s.Operator+"/"+s.Original] = s.Key
		}
		return out
	}
	base := keys("package demo\n\nfunc F(a, b int) bool { return a < b }\n\nfunc G(a, b int) int { return a + b }\n")
	moved := keys("package demo\n\n\n// note\nfunc G(a, b int) int { return a + b }\n\nfunc F(a, b int) bool { return a < b }\n")
	if len(base) != 5 {
		t.Fatalf("sites = %v", base)
	}
	for k, v := range base {
		if moved[k] != v {
			t.Errorf("%s moved: %s -> %s", k, v, moved[k])
		}
	}
	seen := map[string]bool{}
	for _, v := range base {
		if seen[v] {
			t.Errorf("duplicate key %s in %v", v, base)
		}
		seen[v] = true
	}
}

func realMutantOf(t *testing.T, src string, m report.Mutant) ([]byte, error) {
	t.Helper()
	typed, err := engine.TypeCheck("demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return realMutant(typed, allOps, "demo.go", []byte(src), m, false)
}

func TestRealMutantsKeepLinesAndDiffer(t *testing.T) {
	rw := rewriteWith(t, exprSource, allOps)
	for _, s := range rw.Sites {
		m := report.Mutant{Package: "example.com/demo", Function: s.Function, Line: s.At, Key: s.Key, Operator: s.Operator}
		out, err := realMutantOf(t, exprSource, m)
		if err != nil {
			t.Fatalf("%s %s: %v", s.Function, s.Operator, err)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), "demo.go", out, 0); err != nil {
			t.Errorf("%s %s does not parse: %v\n%s", s.Function, s.Operator, err, out)
		}
		if strings.Count(string(out), "\n") != strings.Count(exprSource, "\n") || string(out) == exprSource {
			t.Errorf("%s %s: lines or content wrong", s.Function, s.Operator)
		}
	}
}

func TestRealLogicMutantKeepsGrouping(t *testing.T) {
	src := "package demo\n\nfunc F(a, b, c bool) bool { return a && b && c }\n"
	var inner site
	for _, s := range rewriteWith(t, src, engine.OpSet{engine.Logic: true}).Sites {
		if s.Original == "a && b" {
			inner = s
		}
	}
	m := report.Mutant{Package: "example.com/demo", Function: "F", Line: inner.At, Key: inner.Key, Operator: engine.Logic}
	out, err := realMutantOf(t, src, m)
	if err != nil || !strings.Contains(strings.ReplaceAll(string(out), " ", ""), "return((a)||(b))&&c") {
		t.Fatalf("real mutant = %q, %v", out, err)
	}
}

func TestStandaloneCheckCatchesAMutantThatLeavesAVariableUnused(t *testing.T) {
	src := "package demo\n\nfunc g() {}\n\nfunc F(v int) {\n\tok := v > 0\n\tif ok {\n\t\tg()\n\t}\n}\n"
	srcs := map[string][]byte{"demo.go": []byte(src)}
	typed, err := engine.TypeCheck("demo", srcs)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]int{}
	for _, is := range typed.Issues {
		known[is.Msg]++
	}
	var breaking, fine int
	for _, s := range rewriteWith(t, src, engine.Everything()).Sites {
		m := report.Mutant{Package: "example.com/demo", Function: s.Function, Line: s.At, Key: s.Key, Operator: s.Operator}
		out, err := realMutant(typed, engine.Everything(), "demo.go", []byte(src), m, false)
		if err != nil {
			continue
		}
		if breaksCompile(nil, nil, "demo", srcs, "demo.go", out, known) {
			breaking++
		} else {
			fine++
		}
	}
	if breaking == 0 || fine == 0 {
		t.Fatalf("breaking = %d, fine = %d; want both above zero", breaking, fine)
	}
}

func TestRemovingTheOnlyUseOfAVariableStillCompilesStandalone(t *testing.T) {
	src := "package demo\n\nfunc F(n int) int {\n\tbuf := make([]int, 2)\n\tbuf[0] = n\n\treturn n\n}\n"
	srcs := map[string][]byte{"demo.go": []byte(src)}
	typed, err := engine.TypeCheck("demo", srcs)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]int{}
	for _, is := range typed.Issues {
		known[is.Msg]++
	}
	seen := 0
	for _, s := range rewriteWith(t, src, engine.Everything()).Sites {
		if s.Operator != engine.StatementRemove {
			continue
		}
		m := report.Mutant{Package: "example.com/demo", Function: s.Function, Line: s.At, Key: s.Key, Operator: s.Operator}
		out, err := realMutant(typed, engine.Everything(), "demo.go", []byte(src), m, false)
		if err != nil {
			t.Fatal(err)
		}
		seen++
		if breaksCompile(nil, nil, "demo", srcs, "demo.go", out, known) {
			t.Fatalf("statement removal does not compile:\n%s", out)
		}
		if !strings.Contains(string(out), "_ = buf") {
			t.Fatalf("removal lost the identifier use:\n%s", out)
		}
	}
	if seen == 0 {
		t.Fatal("no statement-remove site")
	}
}
