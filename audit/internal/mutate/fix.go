package mutate

import (
	"fmt"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

func (p *pkgRun) cacheHits() int {
	hits := 0
	for _, m := range p.mutants {
		if m.Cached {
			hits++
		}
	}
	return hits
}

func (p *pkgRun) attachFixes() {
	for i := range p.mutants {
		switch m := &p.mutants[i]; m.Status {
		case report.Survived:
			m.Fix = p.survivorFix(i)
		case report.NotCovered:
			m.Fix = uncoveredFix(*m)
		}
	}
}

func uncoveredFix(m report.Mutant) *report.Fix {
	fn := strings.TrimLeft(m.Function, "(*")
	if i := strings.Index(fn, ")."); i >= 0 {
		fn = fn[i+2:]
	}
	return &report.Fix{
		Explanation: fmt.Sprintf("No test reaches %s at %s:%d, so no mutant of it can be killed.", m.Function, m.File, m.Line),
		Prompt: fmt.Sprintf("Function %s (%s:%d) is run by no test. Write a test that calls it with realistic inputs and asserts its result or effect, "+
			"so that a body returning zero values or doing nothing makes it fail. Reuse the package test helpers and add no sleeps. Then run the tests and confirm they pass on the real code.",
			m.Function, m.File, m.Line),
		SuggestedTest: fmt.Sprintf("func Test%s(t *testing.T) {\n\tgot := %s(/* inputs */)\n\tif got != /* expected, computed without calling %s */ {\n\t\tt.Fatalf(\"%s = %%v\", got)\n\t}\n}\n", strings.ToUpper(fn[:1])+fn[1:], m.Function, fn, fn),
	}
}

var operandHints = map[string]string{
	engine.Boundary:          "call it with the two operands equal, so that the strict and the inclusive comparison differ",
	engine.Cond:              "add one case where the condition holds and one where it does not, and assert the result of each",
	engine.Arith:             "use operands where the two operators give different results, such as 6 and 3, and assert the exact value",
	engine.IncDec:            "assert the value of the variable right after the statement, not only later",
	engine.InvertNegatives:   "use a non-zero operand and assert its sign",
	engine.Logic:             "add the case where exactly one operand is true and assert the result",
	engine.ReturnZero:        "assert the returned value is not the zero value for a non-trivial input",
	engine.ErrorCheckRemoval: "force the error and assert that it is returned",
}

func suggestedTest(m report.Mutant, test string) string {
	hint := operandHints[m.Operator]
	if hint == "" {
		hint = "pick inputs where the original and the replaced forms give different results"
	}
	return fmt.Sprintf("in %s add a case for %s:%d: %s; the replaced form `%s` must make it fail.", test, m.File, m.Line, hint, m.Replacement)
}

func (p *pkgRun) survivorFix(i int) *report.Fix {
	m := p.mutants[i]
	ids := p.covering[i]
	cheapest := ids[0]
	for _, id := range ids {
		if p.mod.walls[id] < p.mod.walls[cheapest] {
			cheapest = id
		}
	}
	name := displayTests(p.pkg.ImportPath, []testID{cheapest})[0]
	if m.Operator != engine.Extreme {
		fix := expressionFix(m, name, p.mod.walls[cheapest].Milliseconds())
		fix.SuggestedTest = suggestedTest(m, name)
		return fix
	}
	return &report.Fix{
		SuggestedTest: fmt.Sprintf("in %s assert the result or effect of %s for a non-trivial input; a zero-value return must make it fail.", name, m.Function),
		Explanation:   fmt.Sprintf("%s can return zero values (or do nothing) and every covering test still passes: its result or effect is never asserted.", m.Function),
		Prompt: fmt.Sprintf("Function %s (%s:%d) is not checked by its tests: replacing its body with a zero-value return keeps every covering test passing. "+
			"Covering tests: %s. Add an assertion on the result or effect of %s to %s, the covering test with the lowest wall time (%d ms), "+
			"so that a body returning zero values or doing nothing makes it fail. Keep the test fast: reuse its setup and add no sleeps or new fixtures. "+
			"Then run the tests and confirm they pass on the real code.",
			m.Function, m.File, m.Line, strings.Join(m.Covering, ", "), m.Function, name, p.mod.walls[cheapest].Milliseconds()),
	}
}

func expressionFix(m report.Mutant, test string, wallMS int64) *report.Fix {
	return &report.Fix{
		Explanation: fmt.Sprintf("In %s, replacing `%s` with `%s` (%s mutant) keeps every covering test passing: what that expression decides is never asserted.", m.Function, m.Original, m.Replacement, m.Operator),
		Prompt: fmt.Sprintf("Expression `%s` in %s (%s:%d) is not checked by its tests: replacing it with `%s` keeps every covering test passing. "+
			"Covering tests: %s. Add an assertion to %s, the covering test with the lowest wall time (%d ms), that fails for the replaced expression: "+
			"pick inputs where the two forms give different results, and for a boundary use the value exactly at the boundary. "+
			"Keep the test fast: reuse its setup and add no sleeps or new fixtures. Then run the tests and confirm they pass on the real code.",
			m.Original, m.Function, m.File, m.Line, m.Replacement, strings.Join(m.Covering, ", "), test, wallMS),
	}
}
