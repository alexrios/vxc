// Package issue holds the issue model of the gosec port.
package issue

import (
	"go/ast"
	"go/token"
	"strconv"
)

// Score is the severity or the confidence of an issue.
type Score int

const (
	// Low is the lowest score.
	Low Score = iota
	// Medium is the middle score.
	Medium
	// High is the highest score.
	High
)

// Issue is one finding of a rule or an analyzer.
type Issue struct {
	Severity   Score
	Confidence Score
	RuleID     string
	What       string
	File       string
	Line       string
	Col        string
	NoSec      bool
	Pos        token.Pos
}

// MetaData is the id, the scores and the message a rule reports with.
type MetaData struct {
	RuleID     string
	Severity   Score
	Confidence Score
	What       string
}

// NewMetaData returns the metadata of a rule.
func NewMetaData(id, what string, severity, confidence Score) MetaData {
	return MetaData{RuleID: id, What: what, Severity: severity, Confidence: confidence}
}

// ID returns the rule id.
func (m MetaData) ID() string {
	return m.RuleID
}

// New returns the issue of ruleID at node of fobj, or an empty issue, which is never reported, when fobj is nil.
func New(fobj *token.File, node ast.Node, ruleID, desc string, severity, confidence Score) *Issue {
	if fobj == nil {
		return &Issue{}
	}
	line, col, pos := "0", "0", token.NoPos
	if node != nil {
		line = getLine(fobj, node)
		col = strconv.Itoa(fobj.Position(node.Pos()).Column)
		pos = node.Pos()
	}
	return &Issue{File: fobj.Name(), Line: line, Col: col, Pos: pos, RuleID: ruleID, What: desc, Confidence: confidence, Severity: severity}
}

func getLine(fobj *token.File, node ast.Node) string {
	start, end := fobj.Line(node.Pos()), fobj.Line(node.End())
	line := strconv.Itoa(start)
	if start != end {
		line += "-" + strconv.Itoa(end)
	}
	return line
}
