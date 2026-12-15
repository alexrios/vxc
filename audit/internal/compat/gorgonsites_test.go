package compat

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSiteIndexAnswersAsTheFormerWalkPerMutant(t *testing.T) {
	files := []string{"testdata/gremlins/mini/calc.go", "gorgonprofile.go", "mutesting.go"}
	for _, dir := range []string{"go/parser", "strconv", "net/http", "encoding/xml"} {
		more, err := filepath.Glob(filepath.Join(runtime.GOROOT(), "src", dir, "*.go"))
		if err != nil || len(more) < 3 {
			t.Fatalf("%s: %v, %d files", dir, err, len(more))
		}
		files = append(files, more[:min(len(more), 12)]...)
	}
	p := NewGorgonProfile("", func(f string) []byte {
		data, err := os.ReadFile(f)
		if err != nil || len(data) > 40000 {
			return nil
		}
		return data
	})
	ops := []string{"if-true", "if-false", "for-true", "loop-condition", "return-zero", "invert-assignments", "assign-compound", "extreme", "cond"}
	asked := 0
	for _, f := range append(files, "missing.go") {
		positions := map[position]bool{{1, 1}: true}
		if pf := p.parsed(f); pf != nil {
			ast.Inspect(pf.file, func(n ast.Node) bool {
				switch v := n.(type) {
				case ast.Stmt, *ast.FuncDecl:
					at := pf.fset.Position(v.Pos())
					positions[position{at.Line, at.Column}], positions[position{at.Line, at.Column + 1}] = true, true
				case ast.Expr:
					at := pf.fset.Position(v.Pos())
					positions[position{at.Line, at.Column}] = true
				}
				return true
			})
		}
		n := 0
		for at := range positions {
			if n++; n > 150 && !strings.Contains(f, "calc") {
				break
			}
			asked++
			m := Mutant{File: f, Line: at.line, Column: at.col}
			if a, b := p.zeroKind(m), p.formerZeroKind(m); a != b {
				t.Fatalf("%s:%v zeroKind %s, was %s", f, at, a, b)
			}
			for name, pair := range map[string][2]bool{
				"if": {p.ifRule(m), p.formerIfRule(m)}, "for": {p.forRule(m), p.formerForRule(m)},
				"assign": {p.assignRule(m), p.formerAssignRule(m)}, "check": {p.errorCheckRule(m), p.formerErrorCheckRule(m)},
			} {
				if pair[0] != pair[1] {
					t.Fatalf("%s:%v %s rule %v, was %v", f, at, name, pair[0], pair[1])
				}
			}
			for _, op := range ops {
				a, b := m, m
				a.Operator, b.Operator = op, op
				p.Relocate(&a)
				p.formerRelocate(&b)
				if a.Line != b.Line || a.Column != b.Column {
					t.Fatalf("%s:%v %s moved to %d:%d, was %d:%d", f, at, op, a.Line, a.Column, b.Line, b.Column)
				}
			}
		}
	}
	if asked < 3000 {
		t.Fatalf("only %d positions asked", asked)
	}
}

func (p *GorgonProfile) formerZeroKind(m Mutant) string {
	pf := p.parsed(m.File)
	name := "zero_value_return_numeric"
	if pf == nil {
		return name
	}
	ast.Inspect(pf.file, func(n ast.Node) bool {
		r, ok := n.(*ast.ReturnStmt)
		if !ok || len(r.Results) == 0 || !formerAt(pf, r.Pos(), &m) {
			return true
		}
		switch e := r.Results[0].(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				name = "zero_value_return_string"
			}
		case *ast.Ident:
			name = "zero_value_return_bool"
		case *ast.CallExpr:
			name = "zero_value_return_error"
		}
		return false
	})
	return name
}

func (p *GorgonProfile) formerIfRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.IfStmt)
		if !ok || s.Cond == nil || !formerAt(pf, s.Cond.Pos(), &m) {
			return true
		}
		if s.Init != nil {
			assign, ok := s.Init.(*ast.AssignStmt)
			keep = ok && assign.Tok != token.DEFINE
		}
		keep = keep && safeCondition(s.Cond)
		return false
	})
	return keep
}

func (p *GorgonProfile) formerAssignRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.AssignStmt)
		if !ok || !formerAt(pf, s.Pos(), &m) {
			return true
		}
		keep = assignmentSite(s)
		return false
	})
	return keep
}

func (p *GorgonProfile) formerErrorCheckRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.IfStmt)
		if !ok || !(formerAt(pf, s.If, &m) || len(s.Body.List) > 0 && formerAt(pf, s.Body.List[0].Pos(), &m)) {
			return true
		}
		isReturn := false
		if len(s.Body.List) == 1 {
			_, isReturn = s.Body.List[0].(*ast.ReturnStmt)
		}
		keep = isReturn && s.Else == nil && s.Init == nil
		return false
	})
	return keep
}

func (p *GorgonProfile) formerForRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.ForStmt)
		if !ok || s.Cond == nil || (!formerAt(pf, s.Cond.Pos(), &m) && !formerAt(pf, s.For, &m)) {
			return true
		}
		keep = safeCondition(s.Cond)
		return false
	})
	return keep
}

func (p *GorgonProfile) formerRelocate(m *Mutant) {
	switch m.Operator {
	case "if-true", "if-false", "invert-assignments", "assign-compound", "loop-condition", "extreme", "return-zero":
	default:
		return
	}
	pf := p.parsed(m.File)
	if pf == nil {
		return
	}
	ast.Inspect(pf.file, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.FuncDecl:
			if m.Operator == "extreme" && pf.fset.Position(s.Pos()).Line == m.Line {
				m.Column = pf.fset.Position(s.Pos()).Column
				return false
			}
		case *ast.ForStmt:
			if m.Operator == "loop-condition" && s.Cond != nil && formerAt(pf, s.Cond.Pos(), m) {
				pos := pf.fset.Position(s.For)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		case *ast.IfStmt:
			if (m.Operator == "if-true" || m.Operator == "if-false") && s.Cond != nil && formerAt(pf, s.Cond.Pos(), m) {
				pos := pf.fset.Position(s.If)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		case *ast.ReturnStmt:
			if m.Operator == "return-zero" && len(s.Results) > 0 && formerAt(pf, s.Results[0].Pos(), m) {
				pos := pf.fset.Position(s.Return)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		case *ast.AssignStmt:
			if (m.Operator == "invert-assignments" || m.Operator == "assign-compound") && formerAt(pf, s.Pos(), m) {
				pos := pf.fset.Position(s.TokPos)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		}
		return true
	})
}

func formerAt(pf *profileFile, pos token.Pos, m *Mutant) bool {
	p := pf.fset.Position(pos)
	return p.Line == m.Line && p.Column == m.Column
}
