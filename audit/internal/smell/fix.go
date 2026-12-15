package smell

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

const contextLines = 3

type explanation struct {
	why    string
	prompt string
}

var explanations = map[string]explanation{
	ruleNoAssertion.id: {
		why:    "A test that never fails lets every regression in the code it runs reach production while still counting as coverage.",
		prompt: "Add an assertion to the test that compares the result with the expected value and fails with t.Errorf or t.Fatalf. The expected value must be computed independently of the code under test.",
	},
	ruleTautology.id: {
		why:    "Comparing a value with itself always succeeds, so the assertion protects nothing and hides that the real check is missing.",
		prompt: "Replace the self-comparison with a comparison between the actual result and an independently computed expected value.",
	},
	ruleSleep.id: {
		why:    "A fixed sleep adds its full duration to every CI run and still flakes when the machine is slower than the guess.",
		prompt: "Remove the fixed sleep. Wait on a channel, a sync primitive or a polled condition with a deadline, or use testing/synctest with a fake clock. Keep the test's runtime the same or lower.",
	},
	ruleMissingHelper.id: {
		why:    "Without t.Helper() a failure is reported at the helper's line instead of the caller's, which sends people to the wrong place.",
		prompt: "Call Helper() on the testing parameter as the first statement of the helper.",
	},
	ruleEmptyTest.id: {
		why:    "An empty test always passes: it reports green for behaviour nobody checks.",
		prompt: "Write the missing test body with a real assertion, or delete the test if the behaviour is already covered.",
	},
	ruleWeakAssertion.id: {
		why:    "A test that only checks for no error, a non-nil value or a non-empty result passes for any wrong answer, so it adds coverage without catching regressions.",
		prompt: "Assert the actual value against an expected one computed independently of the code under test, in addition to the error check.",
	},
	ruleMockOnly.id: {
		why:    "Asserting only that a mock was called proves the wiring, not the result: a wrong value or payload still passes.",
		prompt: "Assert the produced value or the arguments the mock received against expected values, not only the call count.",
	},
	ruleFatalInGoroutine.id: {
		why:    "Stopping the test from another goroutine does not stop it: the failure can be lost or the test can hang.",
		prompt: "Send the failure on a channel and call t.Fatal from the test goroutine, or use t.Error inside the goroutine.",
	},
}

// Attach fills the Fix of every finding with an explanation and an agent-ready prompt, and a patch when the repair is mechanical.
// Files are read relative to root; an unreadable file only means no patch.
func Attach(root string, findings []report.Finding) {
	src := source{root: root}
	for i := range findings {
		f := &findings[i]
		e, ok := explanations[f.Rule]
		if !ok {
			continue
		}
		f.Fix = &report.Fix{
			Explanation: e.why,
			Prompt:      fmt.Sprintf("In %s:%d: %s. %s Keep the test's runtime the same or lower.", f.File, f.Line, f.Message, e.prompt),
		}
		if f.Rule == ruleMissingHelper.id {
			f.Fix.Patch = src.helperPatch(f.File, f.Line)
		}
	}
}

type source struct {
	root  string
	rel   string
	fset  *token.FileSet
	file  *ast.File
	lines []string
}

func (s *source) load(rel string) {
	if s.fset != nil && s.rel == rel {
		return
	}
	s.rel, s.fset, s.file, s.lines = rel, token.NewFileSet(), nil, nil
	src, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(rel)))
	if err != nil {
		return
	}
	file, err := parser.ParseFile(s.fset, rel, src, parser.SkipObjectResolution)
	if err == nil {
		s.file, s.lines = file, strings.Split(string(src), "\n")
	}
}

func (s *source) helperPatch(rel string, line int) string {
	s.load(rel)
	if s.file == nil {
		return ""
	}
	fset, file := s.fset, s.file
	fd := funcAtLine(fset, file, line)
	if fd == nil {
		return ""
	}
	param := testingParam(fd)
	open := fset.Position(fd.Body.Lbrace).Line
	if param == "" || (len(fd.Body.List) > 0 && fset.Position(fd.Body.List[0].Pos()).Line == open) {
		return ""
	}
	return insertAfter(rel, s.lines, open, "\t"+param+".Helper()")
}

func funcAtLine(fset *token.FileSet, file *ast.File, line int) *ast.FuncDecl {
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil && fset.Position(fd.Name.Pos()).Line == line {
			return fd
		}
	}
	return nil
}

func testingParam(fd *ast.FuncDecl) string {
	for _, p := range fd.Type.Params.List {
		if !isTestingType(p.Type) {
			continue
		}
		for _, n := range p.Names {
			if n.Name != "_" {
				return n.Name
			}
		}
	}
	return ""
}

func isTestingType(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "T", "B", "F", "TB":
		return true
	}
	return false
}

func insertAfter(rel string, lines []string, after int, text string) string {
	if after > len(lines) {
		return ""
	}
	start := max(1, after-contextLines+1)
	end := min(len(lines), after+contextLines)
	var b bytes.Buffer
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n@@ -%d,%d +%d,%d @@\n", rel, rel, start, end-start+1, start, end-start+2)
	for n := start; n <= end; n++ {
		fmt.Fprintf(&b, " %s\n", lines[n-1])
		if n == after {
			fmt.Fprintf(&b, "+%s\n", text)
		}
	}
	return b.String()
}
