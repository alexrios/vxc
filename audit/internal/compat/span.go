package compat

import (
	"go/ast"
	"go/parser"
	"strings"
)

// Locate fills the operator column span and replacement token of m from its expression text; it reports false when it cannot.
func Locate(m *Mutant) bool {
	if m.Column < 1 {
		return false
	}
	switch m.Operator {
	case "invert-negatives":
		m.EndLine, m.EndColumn, m.Replacement = m.Line, m.Column+1, "+"
		return true
	case "incdec":
		return locateIncDec(m)
	case "expression-remove":
		if strings.Contains(m.Original, "\n") {
			return false
		}
		m.EndLine, m.EndColumn = m.Line, m.Column+len(m.Original)
		return true
	}
	return locateBinary(m)
}

func locateIncDec(m *Mutant) bool {
	var op, flip string
	switch {
	case strings.HasSuffix(m.Original, "++"):
		op, flip = "++", "--"
	case strings.HasSuffix(m.Original, "--"):
		op, flip = "--", "++"
	default:
		return false
	}
	start := m.Column + len(m.Original) - len(op)
	m.EndLine, m.EndColumn, m.Replacement = m.Line, start+len(op), flip
	m.Column = start
	return true
}

var negations = map[string]string{"==": "!=", "!=": "==", "<": ">=", "<=": ">", ">": "<=", ">=": "<"}

func locateBinary(m *Mutant) bool {
	orig, err := parser.ParseExpr(m.Original)
	if err != nil {
		return false
	}
	ob, ok := orig.(*ast.BinaryExpr)
	if !ok {
		return false
	}
	op := ob.Op.String()
	rb, perr := parser.ParseExpr(m.Replacement)
	if perr != nil {
		return false
	}
	var repl string
	if b, isBinary := rb.(*ast.BinaryExpr); isBinary {
		repl = b.Op.String()
	} else if flipped, known := negations[op]; known && m.Operator == "cond" {
		repl = flipped
	} else {
		return false
	}
	m.Column += int(ob.OpPos) - int(orig.Pos())
	m.EndLine, m.EndColumn, m.Replacement = m.Line, m.Column+len(op), repl
	return true
}
