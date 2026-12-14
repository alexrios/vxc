package gen

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

// VerifyFile verifies the test file at testPath against mutant id of rep; root overrides the report root when not empty.
func VerifyFile(ctx context.Context, rep *report.Report, root, tags string, id int, testPath string) (Verdict, error) {
	if rep.Mutation == nil {
		return Verdict{}, fmt.Errorf("report has no mutation result")
	}
	var mutant *report.Mutant
	for i := range rep.Mutation.Mutants {
		if rep.Mutation.Mutants[i].ID == id {
			mutant = &rep.Mutation.Mutants[i]
		}
	}
	if mutant == nil {
		return Verdict{}, fmt.Errorf("mutant %d is not in the report", id)
	}
	if root == "" {
		root = rep.Root
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return Verdict{}, fmt.Errorf("root: %w", err)
	}
	content, err := os.ReadFile(testPath)
	if err != nil {
		return Verdict{}, fmt.Errorf("read test: %w", err)
	}
	pkgs, err := golist.LoadTags(ctx, root, tags, []string{mutant.Package})
	if err != nil {
		return Verdict{}, err
	}
	if len(pkgs) != 1 {
		return Verdict{}, fmt.Errorf("package %s not found under %s", mutant.Package, root)
	}
	target := Target{ID: mutant.ID, Function: mutant.Function, File: filepath.Base(mutant.File), Line: mutant.Line, Operator: mutant.Operator, Original: mutant.Original}
	verdicts, err := Verify(ctx, pkgs[0], tags, Candidate{Name: filepath.Base(testPath), Content: content}, []Target{target})
	if err != nil {
		return Verdict{}, err
	}
	return verdicts[mutant.ID], nil
}
