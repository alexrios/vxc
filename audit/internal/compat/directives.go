package compat

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

// Flavor names the peer whose in-source suppression comments are read.
type Flavor int

// The peers that have in-source suppression comments.
const (
	FlavorGremlins Flavor = iota + 1
	FlavorGorgon
	FlavorMutesting
)

var directiveMarks = [...]string{FlavorGremlins: "//nomutant:", FlavorGorgon: "gorgon:ignore", FlavorMutesting: "mutator-disable-"}

type rule struct {
	from, to int
	col      int
	all      bool
	classes  map[string]bool
}

// Directives holds the suppression comments of one source file.
type Directives struct {
	rules []rule
}

// ParseDirectives reads //nomutant:, //gorgon:ignore and // mutator-disable-* comments of src; a file that does not parse has none.
func ParseDirectives(src []byte, flavor Flavor) *Directives {
	d := &Directives{}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return d
	}
	spans := nodeSpans(fset, file)
	lineOf := func(p token.Pos) int { return fset.Position(p).Line }
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			line := lineOf(c.Slash)
			own := ownLine(src, fset, c)
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			switch flavor {
			case FlavorGremlins:
				d.gremlins(c.Text, line, own, spans)
			case FlavorGorgon:
				d.gorgon(c.Text, line, own)
			case FlavorMutesting:
				d.mutesting(text, line, spans, src)
			}
		}
	}
	return d
}

func ownLine(src []byte, fset *token.FileSet, c *ast.Comment) bool {
	off := fset.Position(c.Slash).Offset
	for i := off - 1; i >= 0 && src[i] != '\n'; i-- {
		if src[i] != ' ' && src[i] != '\t' {
			return false
		}
	}
	return true
}

type span struct{ from, to int }

func nodeSpans(fset *token.FileSet, file *ast.File) []span {
	var out []span
	ast.Inspect(file, func(n ast.Node) bool {
		switch n.(type) {
		case ast.Stmt, *ast.FuncDecl, *ast.GenDecl:
			out = append(out, span{fset.Position(n.Pos()).Line, fset.Position(n.End()).Line})
		}
		return true
	})
	return out
}

func (d *Directives) gremlins(text string, line int, own bool, spans []span) {
	rest, ok := strings.CutPrefix(text, "//nomutant:")
	if !ok {
		return
	}
	names, _, _ := strings.Cut(strings.TrimSpace(rest), " ")
	r := rule{all: names == "all", classes: map[string]bool{}}
	for _, n := range strings.Split(names, ",") {
		for _, t := range gremlinsTypes {
			if t.key == strings.TrimSpace(n) {
				r.classes[t.class] = true
			}
		}
	}
	r.from, r.to = line, line
	if own {
		r.from, r.to = line+1, line+1
		for _, s := range spans {
			if s.from == line+1 && s.to > r.to {
				r.to = s.to
			}
		}
	} else {
		for _, s := range spans {
			if s.to == line && s.from < r.from {
				r.from = s.from
			}
		}
	}
	d.rules = append(d.rules, r)
}

func (d *Directives) gorgon(text string, line int, _ bool) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "//"))
	rest, ok := strings.CutPrefix(text, "gorgon:ignore")
	if !ok {
		return
	}
	r := rule{from: line + 1, to: line + 1, classes: map[string]bool{}}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		r.all = true
		d.rules = append(d.rules, r)
		return
	}
	name, col, hasCol := strings.Cut(rest, ":")
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if hasCol {
		if c, err := strconv.Atoi(strings.TrimSpace(col)); err == nil {
			r.col = c
		}
	}
	for class, op := range gorgonOperators {
		if op == name {
			r.classes[class] = true
		}
	}
	d.rules = append(d.rules, r)
}

func (d *Directives) mutesting(text string, line int, spans []span, src []byte) {
	switch {
	case strings.HasPrefix(text, "mutator-disable-func"):
		r := rule{all: true, from: line + 1, to: line + 1}
		for _, s := range spans {
			if s.from == line+1 && s.to > r.to {
				r.to = s.to
			}
		}
		d.rules = append(d.rules, r)
	case strings.HasPrefix(text, "mutator-disable-next-line"):
		d.rules = append(d.rules, mutestingNames2(strings.TrimPrefix(text, "mutator-disable-next-line"), line+1, line+1))
	case strings.HasPrefix(text, "mutator-disable-regexp"):
		rest := strings.TrimSpace(strings.TrimPrefix(text, "mutator-disable-regexp"))
		pat, names, _ := strings.Cut(rest, " ")
		re, err := regexp.Compile(pat)
		if err != nil {
			return
		}
		for i, l := range strings.Split(string(src), "\n") {
			if re.MatchString(l) {
				d.rules = append(d.rules, mutestingNames2(names, i+1, i+1))
			}
		}
	}
}

func mutestingNames2(names string, from, to int) rule {
	r := rule{from: from, to: to, classes: map[string]bool{}}
	for _, n := range strings.Split(names, ",") {
		n = strings.TrimSpace(n)
		if n == "*" || n == "" {
			r.all = true
			continue
		}
		for class, name := range mutestingNames {
			if strings.HasPrefix(name, n) {
				r.classes[class] = true
			}
		}
	}
	return r
}

// Suppressed reports whether a directive silences a mutant of class at line.
func (d *Directives) Suppressed(line int, class string) bool {
	return d.SuppressedAt(line, 0, class)
}

// SuppressedAt is Suppressed for a mutant at column; a rule that names a column only silences that column.
func (d *Directives) SuppressedAt(line, column int, class string) bool {
	for _, r := range d.rules {
		if line >= r.from && line <= r.to && (r.col == 0 || r.col == column) && (r.all || r.classes[class]) {
			return true
		}
	}
	return false
}

// ApplyDirectives marks the mutants silenced by in-source comments: SKIPPED for gremlins, dropped for the other peers.
func ApplyDirectives(run *Run, flavor Flavor) {
	if run.Source == nil {
		return
	}
	cache := map[string]*Directives{}
	kept := make([]Mutant, 0, len(run.Mutants))
	for i := range run.Mutants {
		m := &run.Mutants[i]
		d, ok := cache[m.File]
		if !ok {
			d = &Directives{}
			if text := run.text(m.File).text; strings.Contains(text, directiveMarks[flavor]) {
				d = ParseDirectives([]byte(text), flavor)
			}
			cache[m.File] = d
		}
		silenced := d.SuppressedAt(m.Line, m.Column, m.Operator)
		if silenced && flavor != FlavorGremlins {
			continue
		}
		kept = append(kept, *m)
		if silenced {
			kept[len(kept)-1].Status = Skipped
		}
	}
	run.Mutants = kept
}
