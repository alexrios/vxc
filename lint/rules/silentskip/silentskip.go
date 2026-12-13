// Package silentskip is a per-file syntax rule that reports Skip and SkipNow calls with no reason in test files.
package silentskip

import (
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/golang/shallow"
	"github.com/versatile-sh/vxc/lint/rules/internal/hotpath"

	vx "github.com/versatile-sh/vxc/parser/ast"
)

// Name is the rule name used in findings and in rule selection.
const Name = "silent-skip"

// Rule reports x.Skip() and x.SkipNow() with no arguments, on any receiver, in _test.go files.
// Skip with an argument and Skipf are not reported; generated files are skipped.
type Rule struct{}

// Name returns the rule name.
func (Rule) Name() string { return Name }

// SilentOnGenerated reports that Check finds nothing in a generated file.
func (Rule) SilentOnGenerated() bool { return true }

// Check runs the rule on one file.
func (r Rule) Check(f port.File, report port.Report) { r.CheckStore(shallow.FromAST(f), report) }

// CheckStore runs the rule on one file alone; the engine plans it with the other node rules instead.
func (r Rule) CheckStore(t shallow.Tree, report port.Report) bool {
	return shallow.RunNodes(r, t, report)
}

var kinds = shallow.Kinds(vx.KindCallExpr)

// Kinds is the node kinds the rule reads.
func (Rule) Kinds() shallow.KindSet { return kinds }

// Visitor reports the bare Skip calls on Full trees, asking for the bodies of test files.
func (Rule) Visitor() shallow.Visitor { return &visitor{} }

// Bodies asks for every body of a test file, the only place the rule can report.
func (Rule) Bodies(f port.File) port.Need {
	return port.Need{All: f.Test && !f.Generated}
}

type visitor struct {
	t      shallow.Tree
	report port.Report
}

func (v *visitor) Plan(t shallow.Tree, report port.Report) (visit, ok bool) {
	if !t.Test || t.Generated() {
		return false, true
	}
	if !t.Full {
		return false, false
	}
	v.t, v.report = t, report
	return true, true
}

func (v *visitor) Visit(id vx.NodeID) {
	st := v.t.Store
	call := st.CallExpr(id)
	if len(call.Args()) != 0 || st.Kind[call.Fun()] != vx.KindSelectorExpr {
		return
	}
	sel := st.SelectorExpr(vx.NodeID(call.Fun()))
	if name, _ := v.t.Ident(vx.NodeID(sel.Sel())); string(name) == "Skip" || string(name) == "SkipNow" {
		v.report(hotpath.Start(v.t, id), "t.%s without a reason", name)
	}
}
