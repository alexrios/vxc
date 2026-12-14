package mutate

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func runModule(t *testing.T, files map[string]string, opts Options) *report.Mutation {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root := t.TempDir()
	files["go.mod"] = "module example.com/fx\n\ngo 1.22\n"
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := engine.WriteFile(path, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	pkgs, err := golist.Load(ctx, root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	opts.Root, opts.Jobs = root, 2
	if opts.Selection == "" {
		opts.Selection = "cover"
	}
	res, err := Run(ctx, opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func onlyMutant(t *testing.T, res *report.Mutation, function, operator string) report.Mutant {
	t.Helper()
	got := find(res, function, operator)
	if len(got) != 1 {
		t.Fatalf("%s %s mutants = %d, want 1: %+v", function, operator, len(got), res.Mutants)
	}
	return got[0]
}

func TestTestBinaryIsNamedLikeGoTest(t *testing.T) {
	res := runModule(t, map[string]string{
		"naming/naming.go": "package naming\n\nfunc Threshold(n int) bool { return n > 10 }\n",
		"naming/naming_test.go": `package naming

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBinaryName(t *testing.T) {
	if got := filepath.Base(os.Args[0]); got != "naming.test" {
		t.Fatalf("argv0 = %q", got)
	}
	if Threshold(10) {
		t.Fatal("10 is not above the threshold")
	}
}
`}, Options{Operators: "boundary"})
	m := onlyMutant(t, res, "Threshold", "boundary")
	if m.Status != report.Killed || !slices.Equal(m.KilledBy, []string{"TestBinaryName"}) || !slices.Contains(m.Covering, "TestBinaryName") {
		t.Fatalf("mutant = %+v", m)
	}
}

func TestNotCoveredOnlyWhenNoPassingTestRunsTheLine(t *testing.T) {
	res := runModule(t, map[string]string{
		"header/header.go": `package header

var run = func() error { return nil }

func Header() error {
	if err := run(); err != nil {
		return err
	}
	return nil
}
`,
		"header/header_test.go": `package header

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHeaderArgv(t *testing.T) {
	if filepath.Base(os.Args[0]) != "header.test" {
		t.Fatalf("argv0 = %q", os.Args[0])
	}
	if Header() != nil {
		t.Fatal("Header must succeed")
	}
}
`}, Options{Operators: "cond"})
	m := onlyMutant(t, res, "Header", "cond")
	if m.Status == report.NotCovered || !slices.Contains(m.Covering, "TestHeaderArgv") {
		t.Fatalf("mutant = %+v", m)
	}
}

func TestMutatesInsideFunctionLiterals(t *testing.T) {
	res := runModule(t, map[string]string{
		"closure/closure.go": "package closure\n\nfunc Limit() func(int) bool {\n\treturn func(n int) bool { return n < 10 }\n}\n",
		"closure/closure_test.go": `package closure

import "testing"

func TestLimitLow(t *testing.T) {
	if !Limit()(3) {
		t.Fatal("3 is below the limit")
	}
}

func TestLimitBoundary(t *testing.T) {
	if Limit()(10) {
		t.Fatal("10 is not below the limit")
	}
}
`}, Options{Operators: "boundary"})
	m := onlyMutant(t, res, "Limit", "boundary")
	if m.Line != 4 || m.Status != report.Killed || !slices.Equal(m.KilledBy, []string{"TestLimitBoundary"}) {
		t.Fatalf("mutant = %+v", m)
	}
}

func TestArithInAnyExpressionPosition(t *testing.T) {
	res := runModule(t, map[string]string{
		"arith/arith.go": `package arith

import "time"

type Score int

func Gap(a, b int) int { return clamp(a - b) }

func clamp(n int) int {
	if n < 0 {
		return 0
	}
	return n
}

func Index(xs []int, i int) int { return xs[i+1] }

func Ready(a, b int) bool {
	if a-b > 0 {
		return true
	}
	return false
}

func Total(a, b Score) Score { return a + b }

func Wait(d time.Duration) time.Duration { return d * 2 }
`,
		"arith/arith_test.go": `package arith

import (
	"testing"
	"time"
)

func TestArith(t *testing.T) {
	if Gap(1, 2) != 0 {
		t.Fatal("Gap")
	}
	if Index([]int{1, 2, 3}, 0) != 2 {
		t.Fatal("Index")
	}
	if Ready(1, 2) {
		t.Fatal("Ready")
	}
	if Total(1, 2) != 3 {
		t.Fatal("Total")
	}
	if Wait(time.Second) != 2*time.Second {
		t.Fatal("Wait")
	}
}
`}, Options{Operators: "arith"})
	for _, fn := range []string{"Gap", "Index", "Ready", "Total"} {
		m := onlyMutant(t, res, fn, "arith")
		if m.Status != report.Killed {
			t.Fatalf("%s mutant = %+v", fn, m)
		}
	}
	if m := onlyMutant(t, res, "Wait", "arith"); m.Status != report.Killed || m.Original != "d * 2" {
		t.Fatalf("time.Duration arithmetic mutant = %+v", m)
	}
}

func TestBuildTagsReachEveryGoCall(t *testing.T) {
	files := func() map[string]string {
		return map[string]string{
			"tags/tags.go":      "package tags\n\nfunc Big(n int) bool { return n > 10 }\n",
			"tags/unit_test.go": "package tags\n\nimport \"testing\"\n\nfunc TestSmall(t *testing.T) {\n\tif Big(5) {\n\t\tt.Fatal(\"5 is small\")\n\t}\n}\n",
			"tags/e2e_test.go":  "//go:build e2e\n\npackage tags\n\nimport \"testing\"\n\nfunc TestEdge(t *testing.T) {\n\tif Big(10) {\n\t\tt.Fatal(\"10 is not big\")\n\t}\n}\n",
		}
	}
	without := onlyMutant(t, runModule(t, files(), Options{Operators: "boundary"}), "Big", "boundary")
	if without.Status != report.Survived {
		t.Fatalf("without tags = %+v", without)
	}
	with := onlyMutant(t, runModule(t, files(), Options{Operators: "boundary", Tags: "e2e"}), "Big", "boundary")
	if with.Status != report.Killed || !slices.Equal(with.KilledBy, []string{"TestEdge"}) {
		t.Fatalf("with tags = %+v", with)
	}
}

func TestEnvReachesTestRuns(t *testing.T) {
	files := func() map[string]string {
		return map[string]string{
			"env/env.go":       "package env\n\nfunc Big(n int) bool { return n > 10 }\n",
			"env/unit_test.go": "package env\n\nimport \"testing\"\n\nfunc TestSmall(t *testing.T) {\n\tif Big(5) {\n\t\tt.Fatal(\"5 is small\")\n\t}\n}\n",
			"env/gate_test.go": "package env\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestGate(t *testing.T) {\n\tif os.Getenv(\"VXAUDIT_FIXTURE\") != \"on\" {\n\t\treturn\n\t}\n\tif Big(10) {\n\t\tt.Fatal(\"10 is not big\")\n\t}\n}\n",
		}
	}
	without := onlyMutant(t, runModule(t, files(), Options{Operators: "boundary"}), "Big", "boundary")
	if without.Status != report.Survived {
		t.Fatalf("without env = %+v", without)
	}
	with := onlyMutant(t, runModule(t, files(), Options{Operators: "boundary", Env: []string{"VXAUDIT_FIXTURE=on"}}), "Big", "boundary")
	if with.Status != report.Killed || !slices.Equal(with.KilledBy, []string{"TestGate"}) {
		t.Fatalf("with env = %+v", with)
	}
}

func TestSetupRunsOnceAndFailsTheRun(t *testing.T) {
	files := func() map[string]string {
		return map[string]string{"setup/setup.go": "package setup\n\nfunc One() int { return 1 }\n"}
	}
	var log bytes.Buffer
	runModule(t, files(), Options{Operators: "extreme", Setup: "echo generated-by-setup", Log: &log})
	if !strings.Contains(log.String(), "\ngenerated-by-setup\n") {
		t.Fatalf("setup output not logged once: %q", log.String())
	}
	t.Setenv("GOWORK", "off")
	root := t.TempDir()
	if err := engine.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/fx\n\ngo 1.22\n")); err != nil {
		t.Fatal(err)
	}
	if err := engine.WriteFile(filepath.Join(root, "setup", "setup.go"), []byte("package setup\n\nfunc One() int { return 1 }\n")); err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Run(context.Background(), Options{Root: root, Jobs: 2, Setup: "echo broken; exit 3"}, pkgs)
	if err == nil || !strings.Contains(err.Error(), "setup failed") {
		t.Fatalf("setup failure err = %v", err)
	}
}

func TestExamplesAndFuzzSeedsKill(t *testing.T) {
	files := func() map[string]string {
		return map[string]string{
			"seeds/seeds.go": "package seeds\n\nfunc Positive(n int) bool { return n > 0 }\n\nfunc Above(n int) bool { return n > 1 }\n",
			"seeds/seeds_test.go": `package seeds

import (
	"fmt"
	"testing"
)

func ExamplePositive() {
	fmt.Println(Positive(0))
	// Output:
	// false
}

func FuzzAbove(f *testing.F) {
	f.Add(1)
	f.Fuzz(func(t *testing.T, n int) {
		if Above(n) {
			t.Fatal("1 is not above 1")
		}
	})
}
`}
	}
	res := runModule(t, files(), Options{Operators: "boundary"})
	if m := onlyMutant(t, res, "Positive", "boundary"); m.Status != report.Killed || !slices.Equal(m.KilledBy, []string{"ExamplePositive"}) {
		t.Fatalf("example mutant = %+v", m)
	}
	if m := onlyMutant(t, res, "Above", "boundary"); m.Status != report.Killed || !slices.Equal(m.KilledBy, []string{"FuzzAbove"}) {
		t.Fatalf("fuzz mutant = %+v", m)
	}
	pruned := runModule(t, files(), Options{Operators: "boundary", Prune: true})
	kept := prunedNames(pruned.Prune.Kept)
	if !slices.Contains(kept, "ExamplePositive") || !slices.Contains(kept, "FuzzAbove") {
		t.Fatalf("pruned suite lost a killer: %v", kept)
	}
}

func TestIncDecMutatesAndIsNamed(t *testing.T) {
	res := runModule(t, map[string]string{
		"incdec/incdec.go":      "package incdec\n\nfunc Count(xs []int) int {\n\tn := 0\n\tfor range xs {\n\t\tn++\n\t}\n\treturn n\n}\n",
		"incdec/incdec_test.go": "package incdec\n\nimport \"testing\"\n\nfunc TestCount(t *testing.T) {\n\tif Count([]int{1, 2}) != 2 {\n\t\tt.Fatal(\"Count\")\n\t}\n}\n",
	}, Options{Operators: "incdec"})
	m := onlyMutant(t, res, "Count", "incdec")
	if m.Status != report.Killed || m.Original != "n++" || m.Replacement != "n--" {
		t.Fatalf("mutant = %+v", m)
	}
}

func TestAridSkipsAreCounted(t *testing.T) {
	src := "package demo\n\nfunc Note(a, b int) { log.Printf(\"%v\", a < b) }\n\nfunc Logged(a, b int) int {\n\tlog.Printf(\"%d\", a < b)\n\treturn a + b\n}\n"
	typed, err := engine.TypeCheck("demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	rw, err := rewriteSource("example.com/demo", "demo.go", []byte(src), 1, rewriteConfig{ops: classicOperators(t), arid: true, typed: typed})
	if err != nil {
		t.Fatal(err)
	}
	if rw.Arid != 5 {
		t.Fatalf("arid = %d, want 5 (Note: extreme, cond, boundary; Logged: cond, boundary)", rw.Arid)
	}
	for _, s := range rw.Sites {
		if s.Function == "Note" {
			t.Fatalf("arid function mutated: %+v", s)
		}
	}
}
