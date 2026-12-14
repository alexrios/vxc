// Package position maps revive file names and diagnostics to Go source positions.
package position

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Unit is a file of a pass as the revive wrapper of golangci-lint sees it, named by the position of its package clause.
type Unit struct {
	// Name is the file revive reads: the adjusted name of the package clause when that is a .go file.
	Name string
	// File is the file of the pass whose positions stand for Name.
	File    *token.File
	AST     *ast.File
	lines   map[unitKey]token.Pos
	workdir string
}

type unitKey struct {
	name string
	line int
}

// Units returns the .go files of pass named the way golangci-lint names them, leaving out empty files and the ones cgo generates.
func Units(pass *analysis.Pass, workdir string) []*Unit {
	var out []*Unit
	for _, f := range pass.Files {
		tf := pass.Fset.File(f.Pos())
		if tf == nil || tf.LineCount() == 0 {
			continue
		}
		name := pass.Fset.PositionFor(f.Pos(), true).Filename
		if filepath.Ext(name) != ".go" {
			name = tf.Name()
			if filepath.Ext(name) != ".go" {
				continue
			}
		}
		if strings.HasPrefix(filepath.Base(name), "_cgo_") {
			continue
		}
		out = append(out, &Unit{workdir: workdir, Name: name, File: tf, AST: f})
	}
	return out
}

// Redirected reports whether the package clause of the file reads as another file, as it does in what cgo writes.
func (u *Unit) Redirected() bool { return u.Name != u.File.Name() }

// Pos returns the position of a line and column that revive reports in file, which //line directives of the source can move to another name or line.
func (u *Unit) Pos(file string, line, col int) token.Pos {
	pos := u.lineStart(file, line)
	if !pos.IsValid() {
		return token.NoPos
	}
	if col > 1 {
		pos += token.Pos(col - 1)
	}
	return pos
}

func (u *Unit) lineStart(file string, line int) token.Pos {
	if !u.suspect() {
		if u.absolute(file) == u.absolute(u.Name) && line >= 1 && line <= u.File.LineCount() {
			return u.File.LineStart(line)
		}
		return token.NoPos
	}
	if u.lines == nil {
		u.lines = map[unitKey]token.Pos{}
		for i := 1; i <= u.File.LineCount(); i++ {
			p := u.File.PositionFor(u.File.LineStart(i), true)
			k := unitKey{u.absolute(p.Filename), p.Line}
			if _, seen := u.lines[k]; !seen {
				u.lines[k] = u.File.LineStart(i)
			}
		}
	}
	return u.lines[unitKey{u.absolute(file), line}]
}

func (u *Unit) suspect() bool {
	for _, line := range []int{min(2, u.File.LineCount()), u.File.LineCount()} {
		if p := u.File.PositionFor(u.File.LineStart(line), true); p.Filename != u.File.Name() || p.Line != line {
			return true
		}
	}
	return false
}

func (u *Unit) absolute(name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	wd := u.workdir
	if wd == "" {
		wd, _ = os.Getwd()
	}
	return filepath.Join(wd, name)
}

// Report reports a revive failure on every unit that holds its position, with the replacement as its fix when one is given.
func Report(pass *analysis.Pass, units []*Unit, start, end token.Position, name, message, replacement string) {
	for _, u := range units {
		pos := u.Pos(start.Filename, start.Line, start.Column)
		if !pos.IsValid() {
			continue
		}
		to := end.Line
		if name == "exported" {
			to = start.Line
		}
		d := analysis.Diagnostic{Pos: pos, Message: name + ": " + message, Category: typedapi.LinesCategory(to, start.Column == 0)}
		if replacement != "" && !u.Redirected() && u.absolute(start.Filename) == u.absolute(u.File.Name()) && start.Line == u.File.PositionFor(pos, false).Line {
			last := u.File.Pos(u.File.Size())
			if end.Line < u.File.LineCount() {
				last = u.File.LineStart(end.Line+1) - 1
			}
			d.SuggestedFixes = []analysis.SuggestedFix{{TextEdits: []analysis.TextEdit{{
				Pos: u.File.LineStart(start.Line), End: last, NewText: []byte(replacement + "\n"),
			}}}}
		}
		pass.Report(d)
		return
	}
}
