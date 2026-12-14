package compat

import "testing"

const gremlinsParityFile = `package p

const window = 16 * 16

func Wide() int {
	var buf [36 + 9]byte
	return len(buf)
}

func Check(s string, err error) {
	if err != nil {
		panic("bad " + s)
	}
}
`

func TestGremlinsListsConstantArrayAndStringSitesTheCompilerRejects(t *testing.T) {
	run := &Run{Source: func(string) []byte { return []byte(gremlinsParityFile) }}
	have := []Mutant{{File: "p.go", Operator: "cond", Line: 11, Column: 9, Status: Skipped}, {File: "p.go", Operator: "arith", Line: 100, Column: 1}}
	got := map[int]Status{}
	for _, m := range unviableArithSites(run, have) {
		got[m.Line] = m.Status
	}
	want := map[int]Status{3: NotCovered, 6: NotViable, 12: NotCovered}
	if len(got) != len(want) {
		t.Fatalf("sites %v, want %v", got, want)
	}
	for line, status := range want {
		if got[line] != status {
			t.Errorf("line %d: %v, want %v", line, got[line], status)
		}
	}
}
