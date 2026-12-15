package owners

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func memoFixture(tb testing.TB, mutants int) (string, *report.Report) {
	tb.Helper()
	root := tb.TempDir()
	text := "* @all\n*.go @go\n/pkg1/ @one @two\npkg2/** \ndocs/*.md @docs\n/pkg3/file1.go @three\n"
	for i := range 30 {
		text += fmt.Sprintf("/vendor%d/**/x*.go @v%d\n", i, i)
	}
	if err := os.WriteFile(filepath.Join(root, "CODEOWNERS"), []byte(text), 0o644); err != nil {
		tb.Fatal(err)
	}
	r := &report.Report{Mutation: &report.Mutation{}}
	for i := range mutants {
		file := fmt.Sprintf("pkg%d/file%d.go", i%7, i%3)
		if i%5 == 0 {
			file = filepath.Join(root, file)
		}
		r.Mutation.Mutants = append(r.Mutation.Mutants, report.Mutant{File: file})
		r.Findings = append(r.Findings, report.Finding{File: "./" + file}, report.Finding{File: "docs/a.md"}, report.Finding{})
	}
	return root, r
}

func TestAssignGivesEveryItemTheOwnersOfItsOwnLookup(t *testing.T) {
	root, r := memoFixture(t, 200)
	if err := Assign(root, r); err != nil {
		t.Fatal(err)
	}
	rules, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range r.Mutation.Mutants {
		if want := rules.Owners(relative(root, m.File)); !reflect.DeepEqual(m.Owners, want) {
			t.Fatalf("mutant %d: %v, want %v", i, m.Owners, want)
		}
	}
	for i, f := range r.Findings {
		if want := rules.Owners(relative(root, f.File)); !reflect.DeepEqual(f.Owners, want) {
			t.Fatalf("finding %d: %v, want %v", i, f.Owners, want)
		}
	}
	r.Mutation.Mutants[1].Owners[0] = "@changed"
	if r.Mutation.Mutants[22].Owners[0] == "@changed" {
		t.Fatal("two mutants share one owners slice")
	}
}
