// Package swaggo aligns swag annotation comments as golangci-lint 2.15.0's swaggo formatter does (github.com/golangci/swaggoswag
// at 77f2aca3143e, MIT, see NOTICE); the imports pass that follows belongs to the caller.
package swaggo

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
)

var splitAttrs = map[string]bool{
	"@param":    true,
	"@success":  true,
	"@failure":  true,
	"@response": true,
	"@header":   true,
}

var closers = map[byte]byte{
	'"': '"',
	'(': ')',
	'{': '}',
	'[': ']',
}

type edit struct {
	begin       int
	end         int
	replacement []byte
}

func annotationEdits(filename string, src []byte) ([]edit, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var edits []edit
	for _, group := range file.Comments {
		edits = alignGroup(fset, group.List, edits)
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].begin < edits[j].begin })
	return edits, nil
}

// Annotations returns src with the swag attribute comments of each comment group aligned in columns; it never modifies src.
func Annotations(filename string, src []byte) ([]byte, error) {
	edits, err := annotationEdits(filename, src)
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 {
		return src, nil
	}
	var out bytes.Buffer
	out.Grow(len(src))
	last := 0
	for _, e := range edits {
		out.Write(src[last:e.begin])
		out.Write(e.replacement)
		last = e.end
	}
	out.Write(src[last:])
	return out.Bytes(), nil
}

func alignGroup(fset *token.FileSet, list []*ast.Comment, edits []edit) []edit {
	var picked []*ast.Comment
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 1, 4, 1, '\t', 0)
	for _, c := range list {
		attr, body, ok := parseLine(c.Text)
		if !ok {
			continue
		}
		line := "//\t" + attr
		if body != "" {
			line += "\t" + splitBody(attr, body)
		}
		_, _ = w.Write([]byte(line + "\n"))
		picked = append(picked, c)
	}
	_ = w.Flush()
	lines := bytes.Split(buf.Bytes(), []byte("\n"))
	for i, c := range picked {
		edits = append(edits, edit{begin: fset.Position(c.Pos()).Offset, end: fset.Position(c.End()).Offset, replacement: lines[i]})
	}
	return edits
}

func splitBody(attr, body string) string {
	if !splitAttrs[strings.ToLower(attr)] {
		return body
	}
	for i := 0; i < len(body); i++ {
		if end, ok := closers[body[i]]; ok {
			open, depth := body[i], 1
			for i++; i < len(body); i++ {
				if open != end && body[i] == open {
					depth++
				} else if body[i] == end {
					depth--
					if depth == 0 {
						break
					}
				}
			}
		} else if body[i] == ' ' || body[i] == '\t' {
			j := i
			for ; j < len(body) && (body[j] == ' ' || body[j] == '\t'); j++ {
			}
			body = body[:i] + "\t" + body[j:]
		}
	}
	return body
}

var lineExpr = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^\/\/\s+(@[\S.]+)\s*(.*)`) })

func parseLine(text string) (attr, body string, ok bool) {
	m := lineExpr().FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}
