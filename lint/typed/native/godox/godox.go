// Package godox is the godox analyzer of github.com/matoous/godox v1.1.0: a comment line that starts with a keyword
// such as TODO, BUG or FIXME is reported, with the keywords of golangci-lint's godox settings.
package godox

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const commentLimit = 40

var defaultKeywords = []string{"TODO", "BUG", "FIXME"}

// Analyzer is godox with its default keywords: TODO, BUG and FIXME.
var Analyzer = New(nil)

// New returns the analyzer that reports the comment lines starting with one of the keywords.
func New(keywords []string) *analysis.Analyzer {
	if len(keywords) == 0 {
		keywords = defaultKeywords
	}
	return &analysis.Analyzer{
		Name: "godox",
		Doc:  "reports comments that hold a keyword such as TODO, BUG or FIXME, with golangci-lint's godox settings",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range pass.Files {
				for _, group := range f.Comments {
					for _, c := range group.List {
						if err := report(pass, c, keywords); err != nil {
							return nil, err
						}
					}
				}
			}
			return nil, nil
		},
	}
}

// Configure builds the analyzer from a linters.settings.godox entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.GodoxSettings]("godox", m)
	if err != nil {
		return nil, err
	}
	return New(s.Keywords), nil
}

func report(pass *analysis.Pass, c *ast.Comment, keywords []string) error {
	lines, err := matches(c, keywords)
	if err != nil {
		return err
	}
	for _, msg := range lines {
		pass.Report(analysis.Diagnostic{Pos: c.Slash + 1, Message: msg})
	}
	return nil
}

func matches(c *ast.Comment, keywords []string) ([]string, error) {
	scanner := bufio.NewScanner(bytes.NewBufferString(body(c.Text)))
	var out []string
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) < 4 {
			continue
		}
		for _, kw := range keywords {
			if !hasKeyword(line, kw) {
				continue
			}
			shown := string(line)
			if len(line) > commentLimit {
				shown = fmt.Sprintf("%.40s...", line)
			}
			out = append(out, fmt.Sprintf("Line contains %s: %q", strings.Join(keywords, "/"), shown))
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}
	return out, nil
}

func hasKeyword(line []byte, kw string) bool {
	if len(line) < len(kw) {
		return false
	}
	return bytes.EqualFold([]byte(kw), line[:len(kw)]) && !alnumAdjacent(line[len(kw):])
}

func body(comment string) string {
	switch comment[1] {
	case '/':
		return strings.TrimPrefix(comment[2:], " ")
	case '*':
		return comment[2 : len(comment)-2]
	default:
		return comment
	}
}

func alnumAdjacent(rest []byte) bool {
	if len(rest) == 0 {
		return false
	}
	switch rest[0] {
	case ':', ' ', '(':
		return false
	}
	r, _ := utf8.DecodeRune(rest)
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsDigit(r)
}
