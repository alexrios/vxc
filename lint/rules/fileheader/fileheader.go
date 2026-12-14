// Package fileheader is the goheader linter of golangci-lint as a per-file syntax rule: the first comment of a file against a template.
package fileheader

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/kit/wallclock"
	"github.com/versatile-sh/vxc/lint/golang/shallow"
)

// Name is the rule name used in findings and in rule selection.
const Name = "file-header"

// Values are the named values a template may use as {{ NAME }}: Const is matched as literal text, Regexp is searched in the header.
type Values struct {
	Const  map[string]string `yaml:"const,omitempty"`
	Regexp map[string]string `yaml:"regexp,omitempty"`
}

// Options is the header template and its values; with no template the rule reports nothing.
type Options struct {
	Template string `yaml:"template,omitempty"`
	Values   Values `yaml:"values,omitempty"`

	// Year is the year YEAR and YEAR-RANGE stand for; zero is the current year. It is never read from a file.
	Year int `yaml:"-"`
}

// Rule reports a file whose first comment does not match the configured template, naming the first difference.
type Rule struct {
	port.NoBodies
	p *plan
}

// Configure returns a copy of the rule that checks against the template, or an error naming a value that cannot be used.
func (r Rule) Configure(o Options) (Rule, error) {
	r.p = nil
	if o.Template == "" {
		return r, nil
	}
	p, err := newPlan(o, yearOf(o))
	if err != nil {
		return r, err
	}
	r.p = p
	return r, nil
}

// Name returns the rule name.
func (Rule) Name() string { return Name }

// SilentOnGenerated reports that Check finds nothing in a generated file.
func (Rule) SilentOnGenerated() bool { return true }

// Check runs the rule on one file.
func (r Rule) Check(f port.File, report port.Report) {
	if r.p == nil {
		return
	}
	var base token.Pos
	if f.AST != nil {
		base = f.AST.FileStart
	}
	r.p.check(f.Src, f.Path, base, report)
}

// CheckStore runs Check without the node store, which the rule never reads.
func (r Rule) CheckStore(t shallow.Tree, report port.Report) bool {
	if r.p != nil {
		r.p.check(t.Src, t.Path, t.Base, report)
	}
	return true
}

type kind uint8

const (
	literal kind = iota
	text
	pattern
	unknown
)

type segment struct {
	kind       kind
	start, end int
	text       string
	re         *regexp.Regexp
	name       string
	dynamic    bool
}

type plan struct {
	template string
	valueErr string
	segs     []segment
	res      resolver
	usesMod  bool
	compiled sync.Map
}

func newPlan(o Options, year int) (*plan, error) {
	p := &plan{template: o.Template, res: resolver{year: strconv.Itoa(year), consts: upper(o.Values.Const), regexps: upper(o.Values.Regexp)}}
	p.valueErr = p.res.valueError()
	at := 0
	for at < len(o.Template) {
		open, name, end, closed := placeholder(o.Template, at)
		if open < 0 {
			p.segs = append(p.segs, segment{kind: literal, start: at, end: len(o.Template)})
			break
		}
		if open > at {
			p.segs = append(p.segs, segment{kind: literal, start: at, end: open})
		}
		seg := segment{start: open, end: end}
		v, err := p.res.lookup(name, "2000", nil)
		if err != nil {
			return nil, err
		}
		switch {
		case !v.ok:
			seg.kind, seg.name = unknown, strings.ToLower(name)
		case v.pattern:
			seg.kind, seg.text, seg.name, seg.dynamic = pattern, v.text, name, v.dynamic
			if seg.re, err = regexp.Compile(v.text); err != nil {
				return nil, fmt.Errorf("value %s: %w", name, err)
			}
			if v.dynamic {
				seg.re = nil
			}
		default:
			seg.kind, seg.text, seg.name, seg.dynamic = text, v.text, name, v.dynamic
		}
		p.usesMod = p.usesMod || v.dynamic
		p.segs = append(p.segs, seg)
		if !closed {
			break
		}
		at = end
	}
	return p, nil
}

func upper(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[strings.ToUpper(strings.TrimSpace(k))] = v
	}
	return out
}

func placeholder(s string, from int) (open int, name string, end int, closed bool) {
	open = strings.Index(s[from:], "{{")
	if open < 0 {
		return -1, "", 0, false
	}
	open += from
	j := strings.IndexByte(s[open+2:], '}')
	if j < 0 {
		return open, strings.ToUpper(strings.TrimSpace(s[open+2:])), len(s), false
	}
	return open, strings.ToUpper(strings.TrimSpace(s[open+2 : open+2+j])), min(open+2+j+2, len(s)), true
}

type resolver struct {
	year            string
	consts, regexps map[string]string
}

type value struct {
	text    string
	pattern bool
	ok      bool
	dynamic bool
}

func yearRange(year string) string { return `((20\d\d\-` + year + `)|(` + year + `))` }

func (r *resolver) lookup(name, mod string, stack []string) (value, error) {
	switch name {
	case "MOD-YEAR":
		return value{text: mod, ok: true, dynamic: true}, nil
	case "MOD-YEAR-RANGE":
		return value{text: yearRange(mod), pattern: true, ok: true, dynamic: true}, nil
	}
	for _, s := range stack {
		if s == name {
			return value{}, fmt.Errorf("values refer to themselves: %s", strings.Join(append(stack, name), " -> "))
		}
	}
	if v, ok := r.regexps[name]; ok {
		return r.expand(v, mod, append(stack, name), true)
	}
	if v, ok := r.consts[name]; ok {
		return r.expand(v, mod, append(stack, name), false)
	}
	switch name {
	case "YEAR":
		return value{text: r.year, ok: true}, nil
	case "YEAR-RANGE":
		return value{text: yearRange(r.year), pattern: true, ok: true}, nil
	}
	return value{}, nil
}

func (r *resolver) valueError() string {
	names := make([]string, 0, len(r.consts)+len(r.regexps))
	for n := range r.consts {
		names = append(names, n)
	}
	for n := range r.regexps {
		if _, ok := r.consts[n]; !ok {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		if msg := r.calcError(n); msg != "" {
			return msg
		}
	}
	return ""
}

func (r *resolver) raw(name string) (string, bool) {
	if v, ok := r.regexps[name]; ok {
		return v, true
	}
	v, ok := r.consts[name]
	return v, ok
}

func (r *resolver) calcError(name string) string {
	s, _ := r.raw(name)
	for {
		open := strings.Index(s, "{{")
		if open < 0 {
			return ""
		}
		end := strings.Index(s, "}}")
		switch {
		case end < 0:
			return "missed value ending"
		case end < open+2:
			return ""
		}
		raw := strings.TrimSpace(s[open+2 : end])
		sub := strings.ToUpper(raw)
		if _, ok := r.raw(sub); !ok && !slices.Contains([]string{"YEAR", "YEAR-RANGE", "MOD-YEAR", "MOD-YEAR-RANGE"}, sub) {
			return "unknown value name " + strings.ToLower(raw)
		}
		s = s[end+2:]
	}
}

func (r *resolver) expand(s, mod string, stack []string, pattern bool) (value, error) {
	out := value{pattern: pattern, ok: true}
	var b strings.Builder
	at := 0
	for {
		open, name, end, closed := placeholder(s, at)
		if open < 0 {
			b.WriteString(s[at:])
			break
		}
		b.WriteString(s[at:open])
		if !closed {
			out.ok = false
			break
		}
		v, err := r.lookup(name, mod, stack)
		if err != nil {
			return value{}, err
		}
		if !v.ok {
			out.ok = false
		}
		out.dynamic = out.dynamic || v.dynamic
		b.WriteString(v.text)
		at = end
	}
	out.text = b.String()
	return out, nil
}

func (p *plan) regexp(src string) *regexp.Regexp {
	if re, ok := p.compiled.Load(src); ok {
		return re.(*regexp.Regexp)
	}
	re, err := regexp.Compile(src)
	if err != nil {
		return nil
	}
	p.compiled.Store(src, re)
	return re
}

func (p *plan) modYear(path string) string {
	if fi, err := os.Stat(path); err == nil {
		return strconv.Itoa(fi.ModTime().Year())
	}
	return p.res.year
}

func (p *plan) check(src []byte, path string, base token.Pos, report port.Report) {
	fset := token.NewFileSet()
	f, _ := parser.ParseFile(fset, "", src, parser.ParseComments|parser.PackageClauseOnly|parser.SkipObjectResolution)
	if f == nil || !f.Package.IsValid() {
		return
	}
	slash := len(f.Comments) > 0 && f.Comments[0].Pos() < f.Package && !strings.HasPrefix(f.Comments[0].List[0].Text, "/*")
	if p.valueErr != "" {
		if !slash {
			report(base, "%s", p.valueErr)
		}
		return
	}
	if len(f.Comments) == 0 || f.Comments[0].Pos() > f.Package {
		report(base, "Missed header for check")
		return
	}
	list, shift := f.Comments[0].List, 3
	if strings.HasPrefix(list[0].Text, "/*") {
		list, shift = list[:1], 1
	}
	header := strings.TrimSpace((&ast.CommentGroup{List: list}).Text())
	if header == "" {
		if shift == 1 {
			report(base, "Missed header for check")
		}
		return
	}
	mod := ""
	if p.usesMod {
		mod = p.modYear(path)
	}
	at, msg := p.match(header, mod)
	switch {
	case msg == "":
		return
	case at < 0:
		if !slash {
			report(base, "%s", strings.TrimRight(msg, " \t\r\n"))
		}
		return
	}
	report(base+token.Pos(offset(src, header, at, shift)), "%s", strings.TrimRight(msg, " \t\r\n"))
}

func offset(src []byte, header string, at, shift int) int {
	line := strings.Count(header[:at], "\n")
	col := at - (strings.LastIndexByte(header[:at], '\n') + 1)
	off := 0
	for i := 0; i < line; i++ {
		j := bytes.IndexByte(src[off:], '\n')
		if j < 0 {
			off = len(src)
			break
		}
		off += j + 1
	}
	return min(off+col+shift, len(src))
}

func restOfLine(s string, from int) string {
	if from >= len(s) {
		return ""
	}
	s = s[from:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (p *plan) match(header, mod string) (int, string) {
	at := 0
	for _, s := range p.segs {
		if at >= len(header) {
			return at, "Missed string: " + p.template[s.start:]
		}
		switch s.kind {
		case unknown:
			return -1, "Template has unknown value: " + s.name
		case literal:
			lit := p.template[s.start:s.end]
			for k := 0; k < len(lit); k++ {
				if at+k >= len(header) {
					return at + k, "Missed string: " + p.template[s.start+k:]
				}
				if header[at+k] != lit[k] {
					return at + k, "Actual: " + restOfLine(header, at+k) + "\nExpected:" + restOfLine(p.template, s.start+k)
				}
			}
			at += len(lit)
		case text:
			want := s.text
			if s.dynamic {
				v, _ := p.res.lookup(s.name, mod, nil)
				want = v.text
			}
			if !strings.HasPrefix(header[at:], want) {
				return at, "Expected:" + want + ", Actual: " + restOfLine(header, at)
			}
			at += len(want)
		case pattern:
			re, src := s.re, s.text
			if s.dynamic {
				v, _ := p.res.lookup(s.name, mod, nil)
				re, src = p.regexp(v.text), v.text
			}
			if re == nil {
				return 0, ""
			}
			loc := re.FindStringIndex(header[at:])
			if loc == nil {
				return at, "Pattern " + src + " doesn't match."
			}
			at += loc[1]
		}
	}
	if at < len(header) {
		return at, "Unexpected string: " + header[at:]
	}
	return 0, ""
}

func yearOf(o Options) int {
	if o.Year != 0 {
		return o.Year
	}
	return wallclock.Now().Year()
}
