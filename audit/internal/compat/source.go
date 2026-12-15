package compat

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"strings"
)

type sourceText struct {
	text    string
	missing bool
	starts  []int

	parsed bool
	fset   *token.FileSet
	file   *ast.File

	rewrites int
	rewrite  *rewriter
	quoted   *quotedText
}

func newSourceText(data []byte) *sourceText {
	s := &sourceText{text: string(data), missing: data == nil}
	s.starts = make([]int, 1, strings.Count(s.text, "\n")+1)
	for off := 0; ; {
		i := strings.IndexByte(s.text[off:], '\n')
		if i < 0 {
			return s
		}
		off += i + 1
		s.starts = append(s.starts, off)
	}
}

func (s *sourceText) lineCount() int { return len(s.starts) }

func (s *sourceText) line(i int) string {
	if i+1 == len(s.starts) {
		return s.text[s.starts[i]:]
	}
	return s.text[s.starts[i] : s.starts[i+1]-1]
}

func (s *sourceText) syntax() (*token.FileSet, *ast.File) {
	if !s.parsed {
		s.parsed = true
		fset := token.NewFileSet()
		if file, err := parser.ParseFile(fset, "x.go", s.text, parser.SkipObjectResolution); err == nil {
			s.fset, s.file = fset, file
		}
	}
	return s.fset, s.file
}

func (r *Run) text(file string) *sourceText {
	if s, ok := r.texts[file]; ok {
		return s
	}
	if r.texts == nil {
		r.texts = map[string]*sourceText{}
	}
	s := newSourceText(r.Source(file))
	r.texts[file] = s
	return s
}

func (r *Run) refresh(file string) {
	if s, ok := r.texts[file]; ok {
		if data := r.Source(file); string(data) != s.text || (data == nil) != s.missing {
			r.texts[file] = newSourceText(data)
		}
	}
}

type flushFirst struct {
	out *bufio.Writer
	w   io.Writer
}

// Write keeps the order of the two streams: what stdout holds goes out before a line on stderr.
func (f flushFirst) Write(p []byte) (int, error) {
	_ = f.out.Flush()
	return f.w.Write(p)
}

func buffered(stdout, stderr io.Writer) (*bufio.Writer, io.Writer) {
	out := bufio.NewWriterSize(stdout, 1<<16)
	return out, flushFirst{out, stderr}
}
