package ci

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	ruleTestFailed  = "VXA400"
	ruleTestFlaky   = "VXA401"
	ruleBuildFailed = "VXA402"
	ruleVetFailed   = "VXA405"
)

// TestRun converts the result into the report section every renderer reads.
func (r *Result) TestRun() *report.TestRun {
	out := &report.TestRun{
		Mode: string(r.Plan.Mode), Reason: r.Plan.Reason, Base: r.Plan.Base,
		Selected: r.Plan.Selected, Total: r.Plan.Total,
		Reused: r.Build.Reused, Built: r.Build.Built,
		PlanMS: r.Plan.PlanMS, BuildMS: r.Build.WallMS, RunMS: r.Run.WallMS, VetMS: r.Run.VetMS, WallMS: r.Wall,
		Runner: r.Run.Runner, RunnerReason: r.Run.RunnerReason,
		Packages: []report.TestPackage{},
	}
	for _, p := range r.Run.Packages {
		tp := report.TestPackage{Path: p.Package, WallMS: p.WallMS, CPUMS: p.CPUMS, Failed: p.Failed, BuildErr: firstOf(p.BuildErr, p.VetErr), Output: p.Output, FlakyCause: p.Flaky, Tests: []report.TestCase{}}
		for _, t := range p.Tests {
			tp.Tests = append(tp.Tests, report.TestCase{Name: t.Name, Status: string(t.Status), Seconds: t.Seconds, Attempts: t.Attempts})
		}
		out.Packages = append(out.Packages, tp)
	}
	return out
}

// Findings returns one finding per failed or flaky test and per package that did not build, placed at the test function.
func (r *Result) Findings(pkgs []golist.Package) []report.Finding {
	dirs := map[string]string{}
	for _, p := range pkgs {
		dirs[p.ImportPath] = p.Dir
	}
	out := []report.Finding{}
	for _, p := range r.Run.Packages {
		if p.VetErr != "" {
			out = append(out, report.Finding{Rule: ruleVetFailed, Name: "vet-failed", Severity: report.Error, File: dirs[p.Package], Line: 1, Message: "go vet fails on package " + p.Package, Hint: "go test runs these vet checks first and fails the package.", Evidence: p.VetErr})
		}
		if p.BuildErr != "" {
			out = append(out, report.Finding{Rule: ruleBuildFailed, Name: "build-failed", Severity: report.Error, File: dirs[p.Package], Line: 1, Message: "package " + p.Package + " does not build", Hint: "Fix the compile error before the tests can run.", Evidence: p.BuildErr})
			continue
		}
		for _, t := range p.Tests {
			file, line := locate(dirs[p.Package], t.Name)
			switch t.Status {
			case StatusFail:
				out = append(out, report.Finding{Rule: ruleTestFailed, Name: "test-failed", Severity: report.Error, File: file, Line: line, Test: t.Name, Message: t.Name + " failed", Hint: "Fix the test or the code it checks.", Evidence: failureTail(p.Output, t.Name)})
			case StatusFlaky:
				out = append(out, report.Finding{Rule: ruleTestFlaky, Name: "flaky-test", Severity: report.Warning, File: file, Line: line, Test: t.Name, Message: t.Name + " failed and then passed on a retry", Hint: "Find the nondeterminism: shared state, time, ordering or the network."})
			}
		}
		if p.Flaky != "" {
			out = append(out, report.Finding{Rule: ruleTestFlaky, Name: "flaky-package", Severity: report.Warning, File: dirs[p.Package], Line: 1, Message: "the tests of " + p.Package + " failed once (" + p.Flaky + ") and passed on a retry", Hint: "Find the nondeterminism: shared state, time, ordering or the network."})
		}
		if p.Failed && !hasFailedTest(p) && p.VetErr == "" {
			file, line := filepath.Join(dirs[p.Package]), 1
			out = append(out, report.Finding{Rule: ruleTestFailed, Name: "package-failed", Severity: report.Error, File: file, Line: line, Message: "the tests of " + p.Package + " exited with a failure", Hint: "Look for a panic, a timeout or a TestMain that exits.", Evidence: p.Output})
		}
	}
	return out
}

func hasFailedTest(p PackageResult) bool {
	for _, t := range p.Tests {
		if t.Status == StatusFail {
			return true
		}
	}
	return false
}

func failureTail(out, name string) string {
	i := strings.Index(out, "--- FAIL: "+name)
	if i < 0 {
		return ""
	}
	tail := out[i:]
	if len(tail) > 2000 {
		tail = tail[:2000]
	}
	return tail
}

func locate(dir, name string) (string, int) {
	if dir == "" {
		return "", 1
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
	for _, file := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return file, fset.Position(fn.Pos()).Line
			}
		}
	}
	return dir, 1
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
