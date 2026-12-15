// Package nolint reads //nolint directives with the semantics of golangci-lint and filters findings by them.
package nolint

import (
	"bytes"
	"go/ast"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/port"
)

// Unused is the rule id of a directive that suppresses nothing.
const Unused = "nolint-unused"

var aliases = map[string][]string{"gochecknoinits": {"no-init"}, "forbidigo": {"forbid-call"}, "depguard": {"deny-import", "import-policy"}, "lll": {"max-line-length"}, "nonamedreturns": {"named-result"}, "dogsled": {"blank-assign"}, "goheader": {"file-header"}, "grouper": {"decl-groups"}}

var groups = map[string][]string{"govet": {"copylocks", "errorsas", "lostcancel", "nilness", "printf", "unusedresult"}}

var directive = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^nolint( |:|$)`) })

func read(comment string) (list string, bare, ok bool) {
	text := strings.TrimLeft(comment, "/ ")
	if !directive().MatchString(text) {
		return "", false, false
	}
	list, named := strings.CutPrefix(text, "nolint:")
	if !named {
		return "", true, true
	}
	list, _, _ = strings.Cut(list, "//")
	return list, false, true
}

type name struct {
	raw     string
	rules   []string
	unknown bool
}

type entry struct {
	pos       token.Position
	text      string
	blanks    string
	malformed bool
	inline    bool
	filtered  bool
	lint      bool
	bare      bool
	all       bool
	names     []name
	explained bool
	usedAny   bool
	usedAll   bool
	usedName  []bool
}

type span struct {
	from, to int
	entry    *entry
}

// Index holds the directives of one file and the line ranges they cover; build it with Parse, use it from one goroutine.
type Index struct {
	entries []*entry
	spans   []span
}

// Parse is ParseSource reading the file named by fset from disk.
func Parse(fset *token.FileSet, f *ast.File) *Index { return ParseSource(fset, f, nil) }

// ParseSource reads every //nolint comment of f; those the golangci-lint filter honours cover their comment block and the
// longest node on the next line at its column. src is the file's bytes, read from disk when nil.
func ParseSource(fset *token.FileSet, f *ast.File, src []byte) *Index {
	x := &Index{}
	var found []*ast.Comment
	blocks := map[*ast.Comment]block{}
	leaders := map[*ast.Comment]bool{}
	for _, cg := range f.Comments {
		first := true
		for _, c := range cg.List {
			if _, _, ok := read(c.Text); ok {
				from := fset.PositionFor(cg.Pos(), false)
				found = append(found, c)
				blocks[c] = block{from.Line, fset.PositionFor(cg.End(), false).Line, from.Column}
				leaders[c], first = first, false
			}
		}
	}
	lines := newLines(fset, f, src)
	want := make([]start, 0, len(found))
	for _, c := range found {
		want = append(want, blocks[c].next())
	}
	var last map[start]int
	if len(found) > 0 {
		last = ends(fset, f, want)
	}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			e := newEntry(fset.PositionFor(c.Pos(), false), c.Text)
			if !e.lint && !e.filtered {
				continue
			}
			e.inline = lines.inline(e.pos)
			x.entries = append(x.entries, e)
			b, ok := blocks[c]
			if !ok {
				continue
			}
			to := b.to
			if leaders[c] {
				to = max(to, last[b.next()])
			}
			x.spans = append(x.spans, span{b.from, to, e})
		}
	}
	return x
}

type lineText struct {
	fset *token.FileSet
	file *token.File
	src  []byte
	name string
}

func newLines(fset *token.FileSet, f *ast.File, src []byte) *lineText {
	l := &lineText{fset: fset, src: src}
	if tf := fset.File(f.Package); tf != nil {
		l.file, l.name = tf, tf.Name()
	}
	return l
}

func (l *lineText) inline(p token.Position) bool {
	if l.src == nil && l.name != "" {
		l.src, _ = os.ReadFile(filepath.Clean(l.name))
	}
	if l.file == nil || l.src == nil || p.Line < 1 || p.Line > l.file.LineCount() {
		return p.Column > 1
	}
	start := l.file.Offset(l.file.LineStart(p.Line))
	end := start + p.Column - 1
	if start < 0 || end > len(l.src) {
		return p.Column > 1
	}
	return len(bytes.TrimLeft(l.src[start:end], " \t\xef\xbb\xbf")) > 0
}

type block struct{ from, to, col int }

func (b block) next() start { return start{b.to + 1, b.col} }

type start struct{ line, col int }

func newEntry(pos token.Position, comment string) *entry {
	text := strings.TrimSuffix(comment, "\r")
	e := &entry{pos: pos, text: text}
	var list string
	listed := false
	if m := candidate().FindStringSubmatch(text); m != nil {
		e.lint, e.blanks = true, m[1]
		if s := shape().FindStringSubmatch(text); s == nil {
			e.malformed = true
		} else {
			e.explained = strings.TrimSpace(strings.TrimPrefix(s[2], "//")) != ""
			list, listed, e.bare = s[1], true, s[1] == ""
		}
	}
	if l, bare, ok := read(text); ok {
		e.filtered, e.bare, list, listed = true, bare, l, true
	}
	if !listed {
		return e
	}
	for raw := range strings.SplitSeq(list, ",") {
		if raw = strings.TrimSpace(raw); raw != "" && !e.bare {
			e.names = append(e.names, name{raw: raw, rules: resolve(strings.ToLower(raw))})
			e.all = e.all || strings.EqualFold(raw, "all")
		}
	}
	e.usedName = make([]bool, len(e.names))
	return e
}

// Resolve returns the rule ids a //nolint name stands for: the vxlint rules behind a golangci-lint linter name, else the name.
func Resolve(name string) []string { return resolve(name) }

func resolve(name string) []string {
	if ids, ok := aliases[name]; ok {
		return ids
	}
	return []string{name}
}

func ends(fset *token.FileSet, f *ast.File, want []start) map[start]int {
	tf := fset.File(f.Package)
	if tf == nil {
		return endsAll(fset, f, want)
	}
	at := make(map[token.Pos]start, len(want))
	lo, hi := token.Pos(math.MaxInt), token.NoPos
	for _, s := range want {
		if s.line < 1 || s.line > tf.LineCount() {
			continue
		}
		pos := tf.LineStart(s.line) + token.Pos(s.col-1)
		if s.line < tf.LineCount() && pos >= tf.LineStart(s.line+1) {
			continue
		}
		at[pos] = s
		lo, hi = min(lo, pos), max(hi, pos)
	}
	last := make(map[start]int, len(at))
	if len(at) == 0 {
		return last
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n.(type) {
		case nil:
			return false
		case *ast.File, *ast.Comment, *ast.CommentGroup:
		default:
			if from, to := bounds(n); from.IsValid() && to.IsValid() && (to < lo || from > hi) {
				return false
			}
		}
		if s, ok := at[n.Pos()]; ok {
			last[s] = max(last[s], fset.PositionFor(n.End(), false).Line)
		}
		return true
	})
	return last
}

func bounds(n ast.Node) (from, to token.Pos) {
	from, to = n.Pos(), n.End()
	widen := func(g *ast.CommentGroup) {
		if g != nil {
			from, to = min(from, g.Pos()), max(to, g.End())
		}
	}
	switch n := n.(type) {
	case *ast.DeclStmt:
		f, t := bounds(n.Decl)
		from, to = min(from, f), max(to, t)
	case *ast.GenDecl:
		widen(n.Doc)
		for _, s := range n.Specs {
			f, t := bounds(s)
			from, to = min(from, f), max(to, t)
		}
	case *ast.CaseClause:
		from, to = lastOf(from, to, n.Body)
	case *ast.CommClause:
		from, to = lastOf(from, to, n.Body)
	case *ast.LabeledStmt:
		f, t := bounds(n.Stmt)
		from, to = min(from, f), max(to, t)
	case *ast.FuncDecl:
		widen(n.Doc)
	case *ast.ValueSpec:
		widen(n.Doc)
		widen(n.Comment)
	case *ast.TypeSpec:
		widen(n.Doc)
		widen(n.Comment)
	case *ast.ImportSpec:
		widen(n.Doc)
		widen(n.Comment)
	case *ast.Field:
		widen(n.Doc)
		widen(n.Comment)
	}
	return from, to
}

func lastOf(from, to token.Pos, body []ast.Stmt) (token.Pos, token.Pos) {
	if len(body) == 0 {
		return from, to
	}
	f, t := bounds(body[len(body)-1])
	return min(from, f), max(to, t)
}

func endsAll(fset *token.FileSet, f *ast.File, want []start) map[start]int {
	last := make(map[start]int, len(want))
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		pos := fset.PositionFor(n.Pos(), false)
		if s := (start{pos.Line, pos.Column}); slices.Contains(want, s) {
			last[s] = max(last[s], fset.PositionFor(n.End(), false).Line)
		}
		return true
	})
	return last
}

// Suppress drops the findings a directive covers and records which directives matched; findings must be of this file.
func (x *Index) Suppress(found []port.Finding) []port.Finding {
	if len(x.spans) == 0 {
		return found
	}
	kept := found[:0:0]
	for _, f := range found {
		if !x.credit(f) {
			kept = append(kept, f)
		}
	}
	return kept
}

// SuppressMask reports which findings a directive covers and records matched directives; findings must be of this file.
func (x *Index) SuppressMask(found []port.Finding) []bool {
	mask := make([]bool, len(found))
	if len(x.spans) == 0 {
		return mask
	}
	for i, f := range found {
		mask[i] = x.credit(f)
	}
	return mask
}

type match struct {
	entry *entry
	all   bool
	names []int
}

func (x *Index) credit(f port.Finding) bool {
	var inline, own []match
	for _, s := range x.spans {
		if f.Pos.Line < s.from || f.Pos.Line > s.to {
			continue
		}
		m, ok := s.entry.matches(f.Rule)
		if !ok {
			continue
		}
		if s.entry.inline {
			inline = append(inline, m)
		} else {
			own = append(own, m)
		}
	}
	hit := len(inline)+len(own) > 0
	if len(inline) > 0 {
		own = inline
	}
	for _, m := range own {
		m.entry.usedAny = true
		m.entry.usedAll = m.entry.usedAll || m.all
		for _, i := range m.names {
			m.entry.usedName[i] = true
		}
	}
	return hit
}

func (e *entry) matches(rule string) (match, bool) {
	m := match{entry: e}
	if e.bare {
		m.all = true
		return m, true
	}
	for i, n := range e.names {
		if strings.EqualFold(n.raw, "all") {
			m.all = true
			continue
		}
		if n.unknown {
			continue
		}
		if strings.EqualFold(n.raw, rule) {
			m.names = append(m.names, i)
			continue
		}
		for _, r := range n.rules {
			if r == rule || slices.Contains(groups[r], rule) || r == "staticcheck" && strings.HasPrefix(rule, "SA") {
				m.names = append(m.names, i)
				break
			}
		}
	}
	return m, m.all || len(m.names) > 0
}

// Restrict makes every name that known rejects, lowercased, match no finding and never count as unused, as golangci-lint
// treats a name its linter database does not hold: a nolint directive naming no-init then keeps the gochecknoinits finding.
func (x *Index) Restrict(known func(name string) bool) {
	for _, e := range x.entries {
		for i, n := range e.names {
			if l := strings.ToLower(n.raw); l != "all" && !known(l) {
				e.names[i].unknown, e.names[i].rules = true, nil
			}
		}
	}
}

// Unknown returns the sorted, lowercased names Restrict rejected, as the golangci-lint filter collects them: a list that
// starts with all adds none, and a later all resets every name seen so far (reset), so names follow the last reset.
func (x *Index) Unknown() (names []string, reset bool) {
	for _, e := range x.entries {
		if !e.filtered || strings.HasPrefix(strings.TrimLeft(e.text, "/ "), "nolint:all") {
			continue
		}
		for _, n := range e.names {
			if strings.EqualFold(n.raw, "all") {
				names, reset = names[:0], true
				break
			}
			if n.unknown {
				names = append(names, strings.ToLower(n.raw))
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names), reset
}

var mark, slashes = []byte("nolint"), []byte("//")

// Relevant reports whether src may hold a directive that Parse reads and that names a rule running(name) accepts, or
// all rules; when it reports false, Suppress and Unused change nothing. A file with a carriage return is always relevant.
func Relevant(src []byte, running func(rule string) bool) bool {
	if bytes.IndexByte(src, '\r') >= 0 {
		return bytes.Contains(src, mark)
	}
	for at := 0; ; at++ {
		i := bytes.Index(src[at:], slashes)
		if i < 0 {
			return false
		}
		at += i
		start := at + len(slashes)
		for start < len(src) && (src[start] == ' ' || src[start] == '/') {
			start++
		}
		if !bytes.HasPrefix(src[start:], mark) {
			continue
		}
		end := bytes.IndexByte(src[start:], '\n')
		if end < 0 {
			end = len(src) - start
		}
		list, bare, ok := read(string(src[at : start+end]))
		if !ok {
			continue
		}
		if bare {
			return true
		}
		for raw := range strings.SplitSeq(list, ",") {
			raw = strings.ToLower(strings.TrimSpace(raw))
			if raw == "all" || running(raw) || slices.ContainsFunc(resolve(raw), running) {
				return true
			}
		}
	}
}
