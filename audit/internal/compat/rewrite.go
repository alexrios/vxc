package compat

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"hash"
	"io"
	"slices"
	"sort"
	"strings"
)

const rewriteHeader = "package p\n\n"

// A rewriter prints a file with one line changed by printing only the block of declarations that holds the line.
// Blocks are separated by blank lines, across which go/printer carries neither alignment nor comments.
type rewriter struct {
	printed string
	blocks  []block
}

type block struct {
	from, to int
	decls    int
	imports  bool
	located  bool
	tail     int
	head     hash.Cloner
}

func printSource(name, src string) (string, *ast.File, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", nil, err
	}
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, f); err != nil {
		return "", nil, err
	}
	return b.String(), f, nil
}

func printBlock(src string, decls int) (out string, ok bool, err error) {
	out, f, err := printSource("", rewriteHeader+src)
	if err != nil || len(f.Decls) != decls || len(f.Imports) > 0 {
		return "", false, err
	}
	out, ok = strings.CutPrefix(out, rewriteHeader)
	return out, ok, nil
}

// failsInside reports a syntax error on a token of the first size bytes, which no later text can repair:
// the parser names the token it found and looks no further ahead.
func failsInside(err error, size int) bool {
	var list scanner.ErrorList
	return errors.As(err, &list) && slices.ContainsFunc(list, func(e *scanner.Error) bool {
		return e.Pos.Offset < size && strings.Contains(e.Msg, ", found ") && !strings.Contains(e.Msg, "'EOF'")
	})
}

func newRewriter(s *sourceText) *rewriter {
	r := &rewriter{}
	fset, file := s.syntax()
	if file == nil || strings.Contains(s.text, "//line ") || strings.Contains(s.text, "/*line ") {
		return r
	}
	printed, _, err := printSource("", s.text)
	if err != nil {
		return r
	}
	r.printed = printed
	blank := func(i int) bool { return i >= s.lineCount() || strings.TrimSpace(s.line(i)) == "" }
	for _, d := range file.Decls {
		from, to := fset.Position(d.Pos()).Line-1, fset.Position(d.End()).Line
		for from > 0 && !blank(from-1) {
			from--
		}
		for !blank(to) {
			to++
		}
		gen, isGen := d.(*ast.GenDecl)
		b := block{from: from, to: to, decls: 1, imports: isGen && gen.Tok == token.IMPORT}
		if n := len(r.blocks); n > 0 && from < r.blocks[n-1].to {
			last := &r.blocks[n-1]
			last.to, last.imports = max(last.to, to), last.imports || b.imports
			last.decls++
			continue
		}
		r.blocks = append(r.blocks, b)
	}
	return r
}

func (r *rewriter) locate(s *sourceText, b *block) bool {
	if b.located {
		return b.head != nil
	}
	b.located = true
	src := s.text[s.starts[b.from]:s.offset(b.to)]
	if b.imports || strings.Contains(src, "go:build") || strings.Contains(src, "+build") {
		return false
	}
	own, ok, _ := printBlock(src, b.decls)
	if !ok {
		return false
	}
	at := strings.Index(r.printed, "\n\n"+own)
	if at < 0 || strings.Contains(r.printed[at+1:], "\n\n"+own) {
		return false
	}
	tail := at + 2 + len(own)
	if tail < len(r.printed) && r.printed[tail] != '\n' {
		return false
	}
	head := checksumHash()
	_, _ = io.WriteString(head, r.printed[:at+2])
	b.head, _ = head.(hash.Cloner)
	b.tail = tail
	return b.head != nil
}

func (r *rewriter) around(line int) *block {
	i := sort.Search(len(r.blocks), func(i int) bool { return r.blocks[i].to > line })
	if i == len(r.blocks) || line < r.blocks[i].from {
		return nil
	}
	return &r.blocks[i]
}

func (s *sourceText) offset(line int) int {
	if line < len(s.starts) {
		return s.starts[line]
	}
	return len(s.text)
}

func (s *sourceText) replaced(line int, with string) string {
	return s.text[:s.starts[line]] + with + s.text[s.starts[line]+len(s.line(line)):]
}

func (s *sourceText) replacedChecksum(line int, with string) string {
	whole := func() string { return printedChecksum("", s.replaced(line, with)) }
	s.rewrites++
	if s.rewrites == 1 || strings.ContainsAny(with, "\r\n") {
		return whole()
	}
	if s.rewrite == nil {
		s.rewrite = newRewriter(s)
	}
	r := s.rewrite
	b := r.around(line)
	if b == nil || !r.locate(s, b) {
		return whole()
	}
	at := s.starts[line]
	block := s.text[s.starts[b.from]:at] + with + s.text[at+len(s.line(line)):s.offset(b.to)]
	own, ok, err := printBlock(block, b.decls)
	if failsInside(err, len(rewriteHeader)+len(block)) {
		return mutantChecksum([]byte(s.replaced(line, with)))
	}
	if !ok {
		return whole()
	}
	h, err := b.head.Clone()
	if err != nil {
		return whole()
	}
	_, _ = io.WriteString(h, own)
	_, _ = io.WriteString(h, r.printed[b.tail:])
	return fmt.Sprintf("%x", h.Sum(nil))
}
