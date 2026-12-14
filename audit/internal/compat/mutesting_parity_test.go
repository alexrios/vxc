package compat

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const mutestingParityFile = `package p

const n = 36 + 9

func F(a int) int {
	x := 0x10 + 2
	if a > 1 {
		a++
	}
	for range []int{1} {
		x = 0
	}
	switch a {
	case 0:
	case 1:
		x = 1.5
	default:
		x = 2
	}
	return x
}

func G(a int) {
	switch a {
	case 2:
	}
}
`

func mutestingRun(ms ...Mutant) *Run {
	return &Run{Mutants: ms, Source: func(string) []byte { return []byte(mutestingParityFile) }}
}

func TestMutestingKeepsOnlyTheLiteralsAndLoopsThePeerGenerates(t *testing.T) {
	cases := []struct {
		m    Mutant
		want bool
	}{
		{Mutant{Operator: "numbers-incrementer", Original: "7"}, true},
		{Mutant{Operator: "numbers-incrementer", Original: "1.5"}, true},
		{Mutant{Operator: "numbers-decrementer", Original: "0x10"}, false},
		{Mutant{Operator: "numbers-incrementer", Original: "1e3"}, true},
		{Mutant{Operator: "loop-break", Original: "for range xs {}"}, true},
		{Mutant{Operator: "loop-break", Original: "for i := 0; i < n; i++ {}"}, false},
	}
	for _, c := range cases {
		if got := mutestingGenerates(c.m); got != c.want {
			t.Errorf("%s %q: got %v want %v", c.m.Operator, c.m.Original, got, c.want)
		}
	}
}

func TestMutestingDropsStatementRemovalOfASoleBranchStatement(t *testing.T) {
	sole := Mutant{File: "p.go", Operator: "statement-remove", Line: 8, Column: 3}
	other := Mutant{File: "p.go", Operator: "statement-remove", Line: 6, Column: 2}
	branch := Mutant{File: "p.go", Operator: "branch-if", Line: 7, Column: 2}
	run := mutestingRun(sole, other, branch)
	Mutesting{}.prepare(run)
	var statements int
	for _, m := range run.Mutants {
		if m.Type == "statement/remove" {
			statements++
		}
	}
	if statements != 1 {
		t.Fatalf("statement/remove kept %d, want 1", statements)
	}
}

func TestMutestingListsArrayLengthAndCaseSitesTheCompilerRejects(t *testing.T) {
	run := mutestingRun(Mutant{File: "p.go", Operator: "arith", Line: 100, Column: 1}, Mutant{File: "p.go", Operator: "branch-case", Line: 100, Column: 1})
	Mutesting{}.prepare(run)
	got, lived := map[string]int{}, 0
	for _, m := range run.Mutants {
		if m.Status == NotViable {
			got[m.Type]++
		}
		if m.Status == Lived && m.Type == "branch/case" {
			lived++
		}
	}
	if got["arithmetic/base"] != 2 || got["branch/case"] != 2 || lived != 1 {
		t.Fatalf("not viable sites: %v, surviving empty cases: %d", got, lived)
	}
}

func TestLocateKeepsTheWholeSpanOfAnExpressionRemoval(t *testing.T) {
	m := Mutant{Operator: "expression-remove", Line: 3, Column: 5, Original: "a || b || c", Replacement: "a || b"}
	if !Locate(&m) || m.Column != 5 || m.EndColumn != 16 || m.Replacement != "a || b" {
		t.Fatalf("located %+v", m)
	}
}

func TestMutestingKeepsStatementRemovalOfASoleElseStatement(t *testing.T) {
	src := "package p\n\nfunc F(a int) {\n\tif a > 0 {\n\t\ta++\n\t} else {\n\t\ta--\n\t}\n}\n"
	run := &Run{Source: func(string) []byte { return []byte(src) }, Mutants: []Mutant{
		{File: "p.go", Operator: "statement-remove", Line: 5, Column: 3},
		{File: "p.go", Operator: "statement-remove", Line: 7, Column: 3},
		{File: "p.go", Operator: "branch-if", Line: 4, Column: 2},
	}}
	Mutesting{}.prepare(run)
	var lines []int
	for _, m := range run.Mutants {
		if m.Type == "statement/remove" {
			lines = append(lines, m.Line)
		}
	}
	if len(lines) != 1 || lines[0] != 7 {
		t.Fatalf("statement/remove kept at %v, want only line 7", lines)
	}
}

func TestMutestingSkipsNumericArgumentsOfMake(t *testing.T) {
	src := "package p\n\nfunc F(n int) []int {\n\tb := make([]int, 1, n+2)\n\treturn append(b, 3)\n}\n"
	run := &Run{Source: func(string) []byte { return []byte(src) }, Mutants: []Mutant{
		{File: "p.go", Operator: "numbers-incrementer", Original: "1", Line: 4, Column: 19},
		{File: "p.go", Operator: "numbers-incrementer", Original: "2", Line: 4, Column: 24},
		{File: "p.go", Operator: "numbers-incrementer", Original: "3", Line: 5, Column: 18},
	}}
	Mutesting{}.prepare(run)
	if len(run.Mutants) != 1 || run.Mutants[0].Original != "3" {
		t.Fatalf("kept %+v, want only the literal outside make", run.Mutants)
	}
}

func TestMutestingCountsACompileFailureAsAKillInItsOwnFormatAndSaysSo(t *testing.T) {
	run := &Run{Source: func(string) []byte { return []byte("package p\n\nfunc F() int { return 1 + 2 }\n") }, Mutants: []Mutant{
		{File: "p.go", Operator: "arith", Line: 3, Column: 25, EndLine: 3, EndColumn: 26, Original: "+", Replacement: "-", Status: NotViable},
	}}
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	Mutesting{}.WriteMutesting(&stdout, &stderr, run)
	raw, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Stats  struct{ KilledCount, SkippedCount int64 } `json:"stats"`
		Killed []json.RawMessage                         `json:"killed"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Stats.KilledCount != 1 || doc.Stats.SkippedCount != 0 || len(doc.Killed) != 1 {
		t.Fatalf("stats %+v killed %d", doc.Stats, len(doc.Killed))
	}
	if !strings.Contains(stderr.String(), "1 mutants do not compile") {
		t.Fatalf("note missing: %q", stderr.String())
	}
}

func TestMutestingEmptyCaseBodyIsAnEquivalentMutantThatSurvives(t *testing.T) {
	src := "package p\n\nfunc F(a int) int {\n\tswitch a {\n\tcase 1:\n\tdefault:\n\t\ta = 2\n\t}\n\treturn a\n}\n"
	run := &Run{Source: func(string) []byte { return []byte(src) }, Mutants: []Mutant{
		{File: "p.go", Operator: "branch-case", Type: "branch/case", Line: 7, Column: 3, Original: "a = 2", Status: Killed},
	}}
	Mutesting{}.prepare(run)
	var empty *Mutant
	for i := range run.Mutants {
		if run.Mutants[i].Line == 5 {
			empty = &run.Mutants[i]
		}
	}
	if empty == nil || empty.Status != Lived {
		t.Fatalf("empty case = %+v, want a survivor", empty)
	}
}
