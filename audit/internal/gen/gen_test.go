package gen

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/mutate"
	"github.com/versatile-sh/vxc/audit/report"
)

const fixtureSource = `package fx

func Below(a, b int) bool { return a < b }

func Total(a, b int) int { return a + b }
`

const fixtureTest = `package fx

import "testing"

func TestWeak(t *testing.T) {
	if !Below(1, 2) {
		t.Fatal("below")
	}
	_ = Total(2, 0)
}
`

func fixture(t *testing.T) *report.Report {
	t.Helper()
	return fixtureOf(t, fixtureSource, fixtureTest)
}

func fixtureOf(t *testing.T, source, tests string) *report.Report {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"go.mod": "module fx\n\ngo 1.21\n", "fx.go": source, "fx_test.go": tests}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := golist.Load(context.Background(), root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	mut, err := mutate.Run(context.Background(), mutate.Options{Root: root, Operators: "boundary,arith,incdec", Jobs: 2}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	rep := &report.Report{Root: root, Mutation: mut}
	rep.Summarize()
	return rep
}

func mutantOf(t *testing.T, rep *report.Report, function, operator string) report.Mutant {
	t.Helper()
	for _, m := range rep.Mutation.Mutants {
		if m.Function == function && m.Operator == operator {
			return m
		}
	}
	t.Fatalf("no %s mutant of %s", operator, function)
	return report.Mutant{}
}

func writeCandidate(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("package fx\n\nimport \"testing\"\n\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func verify(t *testing.T, rep *report.Report, mutant report.Mutant, name, body string) Verdict {
	t.Helper()
	v, err := VerifyFile(context.Background(), rep, "", "", mutant.ID, writeCandidate(t, name, body))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestProof(t *testing.T) {
	rep := fixture(t)
	below := mutantOf(t, rep, "Below", "boundary")
	total := mutantOf(t, rep, "Total", "arith")
	if below.Status != report.Survived || total.Status != report.Survived {
		t.Fatalf("fixture mutants must survive: %s, %s", below.Status, total.Status)
	}

	t.Run("refuses a candidate that fails on the original", func(t *testing.T) {
		v := verify(t, rep, below, "bad_test.go", "func TestBad(t *testing.T) {\n\tif !Below(2, 1) {\n\t\tt.Fatal(\"wrong\")\n\t}\n}\n")
		if v.Accepted || !strings.Contains(v.Reason, "fails on the original") {
			t.Fatalf("verdict = %+v", v)
		}
	})
	t.Run("refuses a candidate that does not kill the mutant", func(t *testing.T) {
		v := verify(t, rep, below, "same_test.go", "func TestSame(t *testing.T) {\n\tif !Below(1, 2) {\n\t\tt.Fatal(\"wrong\")\n\t}\n}\n")
		if v.Accepted || !strings.Contains(v.Reason, "does not kill") {
			t.Fatalf("verdict = %+v", v)
		}
	})
	t.Run("refuses a candidate that does not compile", func(t *testing.T) {
		v := verify(t, rep, below, "broken_test.go", "func TestBroken(t *testing.T) {\n\tundefinedCall()\n}\n")
		if v.Accepted || !strings.Contains(v.Reason, "does not compile") {
			t.Fatalf("verdict = %+v", v)
		}
	})
	t.Run("accepts a candidate that kills the mutant", func(t *testing.T) {
		v := verify(t, rep, below, "edge_test.go", "func TestEdge(t *testing.T) {\n\tif Below(2, 2) {\n\t\tt.Fatal(\"equal is not below\")\n\t}\n}\n")
		if !v.Accepted {
			t.Fatalf("verdict = %+v", v)
		}
	})
	t.Run("tier 1 kills the boundary and the arith mutant", func(t *testing.T) {
		survivedBefore := res(rep)
		got, err := Run(context.Background(), rep, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Killed != survivedBefore || got.SurvivedAfter != 0 || got.ScoreAfter <= got.ScoreBefore {
			t.Fatalf("result = %+v (survived before %d)", got, survivedBefore)
		}
		if rep.Mutation.KilledByGenerated != survivedBefore {
			t.Fatalf("KilledByGenerated = %d", rep.Mutation.KilledByGenerated)
		}
		data, err := os.ReadFile(filepath.Join(rep.Root, "fx_vxaudit_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"TestBelow_vxaudit", "TestTotal_vxaudit", "reflect.DeepEqual"} {
			if !strings.Contains(string(data), want) {
				t.Fatalf("generated file lacks %q:\n%s", want, data)
			}
		}
		cmd := exec.Command("go", "test", "-count=1", "./...")
		cmd.Dir = rep.Root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated tests fail on the original: %v\n%s", err, out)
		}
		if mutantOf(t, rep, "Below", "boundary").GeneratedTest == "" {
			t.Fatal("GeneratedTest not recorded")
		}
	})
}

func res(rep *report.Report) int {
	n := 0
	for _, m := range rep.Mutation.Mutants {
		if m.Status == report.Survived {
			n++
		}
	}
	return n
}

func TestCoverPicksFewestCases(t *testing.T) {
	diffs := map[int]map[int]bool{1: {5: true, 7: true}, 2: {7: true}, 3: {9: true}}
	got := cover(diffs)
	if len(got) != 2 || got[0] != 7 || got[1] != 9 {
		t.Fatalf("cover = %v, want [7 9]", got)
	}
}

func TestExtendAppendsCases(t *testing.T) {
	plan := &fnPlan{key: "Below", testName: "TestBelow_vxaudit", call: "Below",
		slots: []slot{{field: "in0", text: "int"}, {field: "in1", text: "int"}}, results: []string{"bool"}}
	first, err := newTestFile("fx", plan, []testCase{{args: []string{"1", "2"}, want: []string{"true"}}})
	if err != nil {
		t.Fatal(err)
	}
	next, err := extendTestFile(first, "fx", plan, []testCase{{args: []string{"2", "2"}, want: []string{"false"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(next), "func TestBelow_vxaudit") != 1 || !strings.Contains(string(next), `"vx_2"`) || !strings.Contains(string(next), "in0: 2, in1: 2, want0: false") {
		t.Fatalf("extended file:\n%s", next)
	}
}

func TestPoolsBoundAroundMinedConstants(t *testing.T) {
	typed, err := engine.TypeCheck("fx", map[string][]byte{"a.go": []byte("package fx\n\nfunc F(n int8) bool { return n >= 127 }\n")})
	if err != nil {
		t.Fatal(err)
	}
	fn := engine.FindFunc(typed.Fset, typed.Files["a.go"], "F")
	plan, why := analyze(typed, fn)
	if plan == nil {
		t.Fatal(why)
	}
	pool := strings.Join(plan.slots[0].pool, " ")
	for _, want := range []string{"int8(126)", "int8(127)", "int8(0)", "int8(-128)"} {
		if !strings.Contains(pool, want) {
			t.Fatalf("pool %q lacks %s", pool, want)
		}
	}
	if strings.Contains(pool, "128)") && !strings.Contains(pool, "-128)") {
		t.Fatalf("pool %q holds an out-of-range value", pool)
	}
}

const richSource = `package fx

type Pt struct{ X, Y int }

func (p Pt) Far(limit int) bool { return p.X+p.Y > limit }

func Count(xs []int) int {
	n := 0
	for range xs {
		n++
	}
	return n
}

func Short(s string) bool { return len(s) < 3 }
`

const richTest = `package fx

import "testing"

func TestWeak(t *testing.T) {
	_ = Pt{X: 1}.Far(0)
	_ = Count([]int{1, 2, 3, 4})
	_ = Short("abcdef")
}
`

func TestTier1HandlesStructsSlicesStringsAndMethods(t *testing.T) {
	rep := fixtureOf(t, richSource, richTest)
	before := res(rep)
	if before < 4 {
		t.Fatalf("want at least 4 survivors, got %d", before)
	}
	got, err := Run(context.Background(), rep, Options{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Killed != before || len(got.Refused) != 0 {
		t.Fatalf("killed %d of %d, refused %+v, notes %v", got.Killed, before, got.Refused, got.Notes)
	}
	if _, err := os.Stat(filepath.Join(rep.Root, "fx_vxaudit_test.go")); err == nil {
		t.Fatal("dry run wrote a file")
	}
	if len(got.Changes) != 1 || !strings.Contains(string(got.Changes[0].New), "TestPt_Far_vxaudit") {
		t.Fatalf("changes = %+v", got.Changes)
	}
}

const shadowSource = `package fx

import "time"

func Pick(new int) (int, error) { return new, nil }

func Wait(time int) time.Duration { return 0 }

func Plain(a int) int { return a }
`

func rewriteExtreme(t *testing.T, function string) ([]byte, error) {
	t.Helper()
	srcs := map[string][]byte{"a.go": []byte(shadowSource)}
	typed, err := engine.TypeCheck("fx", srcs)
	if err != nil {
		t.Fatal(err)
	}
	return rewriteFile(typed, "a.go", srcs["a.go"], []Target{{ID: 1, Function: function, File: "a.go", Operator: engine.Extreme}})
}

func TestRewriteExtremeSurvivesShadowedNew(t *testing.T) {
	out, err := rewriteExtreme(t, "Pick")
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if strings.Contains(got, "*new(") || !strings.Contains(got, "var (vxauditZero0 int; vxauditZero1 error); return vxauditZero0, vxauditZero1") {
		t.Fatalf("shadowed new:\n%s", got)
	}
}

func TestRewriteExtremeRefusesShadowedPackage(t *testing.T) {
	if _, err := rewriteExtreme(t, "Wait"); err == nil || !strings.Contains(err.Error(), "no zero return") {
		t.Fatalf("err = %v, want no zero return", err)
	}
}

func TestRewriteExtremeUsesBuiltinNewWhenFree(t *testing.T) {
	out, err := rewriteExtreme(t, "Plain")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "if vxauditMutant() == 1 { return *new(int) };") {
		t.Fatalf("plain:\n%s", out)
	}
}
