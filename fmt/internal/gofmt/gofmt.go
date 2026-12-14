// Package gofmt is cmd/gofmt of the pinned Go release as a library: parse, rewrite, simplify and print as the command
// does. The other files are generated from GOROOT by fmt/internal/vendor.
package gofmt

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/fmt/internal/goprinter"
)

var parserMode = parser.ParseComments | parser.SkipObjectResolution

const printerNormalizeNumbers = 1 << 30

// Config is the printer configuration of gofmt: tabs for indentation, spaces for alignment, normalized number literals.
var Config = goprinter.Config{Mode: goprinter.UseSpaces | goprinter.TabIndent | printerNormalizeNumbers, Tabwidth: 8}

// Rule is a parsed rewrite rule of the form "pattern -> replacement", as given to gofmt -r.
type Rule struct {
	pattern, replace ast.Expr
	err              error
}

// RewriteRule is a rewrite rule of golangci-lint's gofmt settings: a pattern or replacement that does not parse makes
// Source fail on every file with golangci-lint's error, as golangci-lint's gofmt does.
func RewriteRule(pattern, replacement string) Rule {
	var r Rule
	if r.pattern, r.err = parseExpression(pattern, "pattern"); r.err != nil {
		return r
	}
	r.replace, r.err = parseExpression(replacement, "replacement")
	return r
}

// Err is the error a RewriteRule fails every file with, or nil.
func (r Rule) Err() error { return r.err }

func parseExpression(s, what string) (ast.Expr, error) {
	x, err := parser.ParseExpr(s)
	if err != nil {
		return nil, &expressionError{what: what, src: s, err: err}
	}
	return x, nil
}

type expressionError struct {
	what, src string
	err       error
}

func (e *expressionError) Error() string {
	return "parsing " + e.what + " " + strconv.Quote(e.src) + " at " + e.err.Error() + "\n"
}

func (e *expressionError) Unwrap() error { return e.err }

// ParseRule parses a rewrite rule of the form "pattern -> replacement".
func ParseRule(s string) (Rule, error) {
	f := strings.Split(s, "->")
	if len(f) != 2 {
		return Rule{}, errors.New("rewrite rule must be of the form 'pattern -> replacement'")
	}
	pattern, err := parser.ParseExpr(f[0])
	if err != nil {
		return Rule{}, fmt.Errorf("parsing pattern %s at %w", f[0], err)
	}
	replace, err := parser.ParseExpr(f[1])
	if err != nil {
		return Rule{}, fmt.Errorf("parsing replacement %s at %w", f[1], err)
	}
	return Rule{pattern: pattern, replace: replace}, nil
}

// Options selects the -s pass and the -r rules, applied in order.
type Options struct {
	Simplify bool
	Rules    []Rule
}

// Source formats src as gofmt does; fragment accepts a program fragment, as gofmt does on standard input.
func Source(filename string, src []byte, o Options, fragment bool) ([]byte, error) {
	fset := token.NewFileSet()
	file, sourceAdj, indentAdj, err := parse(fset, filename, src, fragment)
	if err != nil {
		return nil, err
	}
	if sourceAdj == nil {
		for _, r := range o.Rules {
			if r.err != nil {
				return nil, r.err
			}
			file = rewriteFile(fset, r.pattern, r.replace, file)
		}
	}
	ast.SortImports(fset, file)
	if o.Simplify {
		simplify(file)
	}
	return format(fset, file, sourceAdj, indentAdj, src, Config)
}

// Parse parses src as gofmt does, as a whole file; the tree carries no object resolution.
func Parse(fset *token.FileSet, filename string, src []byte) (*ast.File, error) {
	return parser.ParseFile(fset, filename, src, parserMode)
}

// Simplify applies the gofmt -s rewrites to f in place.
func Simplify(f *ast.File) { simplify(f) }

// Apply parses src as gofmt does, sorts the imports, lets edit change the tree, then prints it with gofmt's printer;
// this is the frame gofumpt runs its rules in.
func Apply(filename string, src []byte, fragment bool, edit func(*token.FileSet, *ast.File)) ([]byte, error) {
	fset := token.NewFileSet()
	file, sourceAdj, indentAdj, err := parse(fset, filename, src, fragment)
	if err != nil {
		return nil, err
	}
	ast.SortImports(fset, file)
	edit(fset, file)
	return format(fset, file, sourceAdj, indentAdj, src, Config)
}
