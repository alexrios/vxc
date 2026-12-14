// Package decorder is the decorder analyzer of gitlab.com/bosi/decorder v0.4.2: the order and the number of the type,
// const, var and func declarations of a file, and the position of its init functions.
package decorder

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Options are the settings of the analyzer: the declaration order, and the checks it turns off.
type Options struct {
	Order                     string
	IgnoreUnderscoreVars      bool
	DisableDecNumCheck        bool
	DisableTypeDecNumCheck    bool
	DisableConstDecNumCheck   bool
	DisableVarDecNumCheck     bool
	DisableDecOrderCheck      bool
	DisableInitFuncFirstCheck bool
}

// Analyzer is decorder with the golangci-lint 2.15.0 defaults: type, const, var, func order and no declaration checks.
var Analyzer = New(Options{
	Order:                     "type,const,var,func",
	DisableDecNumCheck:        true,
	DisableDecOrderCheck:      true,
	DisableInitFuncFirstCheck: true,
})

// New returns the analyzer for the options.
func New(o Options) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "decorder",
		Doc:  "check declaration order and count of types, constants, variables and functions",
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, o)
		},
	}
}

// Configure builds the analyzer from a linters.settings.decorder entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.DecorderSettings]("decorder", m)
	if err != nil {
		return nil, err
	}
	return New(Options{
		Order:                     s.Order(),
		IgnoreUnderscoreVars:      s.IgnoreUnderscoreVars,
		DisableDecNumCheck:        !s.CheckDecNum,
		DisableTypeDecNumCheck:    s.SkipTypeDecNum,
		DisableConstDecNumCheck:   s.SkipConstDecNum,
		DisableVarDecNumCheck:     s.SkipVarDecNum,
		DisableDecOrderCheck:      !s.CheckDecOrder,
		DisableInitFuncFirstCheck: !s.CheckInitFuncFirst,
	}), nil
}

type funcPos struct {
	start, end token.Pos
}

type checker struct {
	pass   *analysis.Pass
	o      Options
	counts map[token.Token]int
	order  []string
	funcs  []funcPos
}

var tokenByName = map[string]token.Token{
	token.TYPE.String():  token.TYPE,
	token.CONST.String(): token.CONST,
	token.VAR.String():   token.VAR,
	token.FUNC.String():  token.FUNC,
}

func run(pass *analysis.Pass, o Options) (any, error) {
	for _, f := range pass.Files {
		ast.Inspect(f, declNumAndOrder(pass, o))
		if !o.DisableInitFuncFirstCheck {
			ast.Inspect(f, initFuncFirst(pass))
		}
	}
	return nil, nil
}

func initFuncFirst(pass *analysis.Pass) func(ast.Node) bool {
	nonInitFound := false
	return func(n ast.Node) bool {
		dec, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}
		if dec.Name.Name == "init" && dec.Recv == nil {
			if nonInitFound {
				pass.Report(analysis.Diagnostic{Pos: dec.Pos(), Message: "init func must be the first function in file"})
			}
		} else {
			nonInitFound = true
		}
		return true
	}
}

func declNumAndOrder(pass *analysis.Pass, o Options) func(ast.Node) bool {
	if o.DisableDecNumCheck && o.DisableDecOrderCheck {
		return func(ast.Node) bool { return true }
	}
	c := &checker{pass: pass, o: o, counts: map[token.Token]int{}, order: strings.Split(o.Order, ",")}
	for i := range c.order {
		c.order[i] = strings.TrimSpace(c.order[i])
	}
	return func(n ast.Node) bool {
		if fd, ok := n.(*ast.FuncDecl); ok {
			c.handleFuncDec(fd)
			return true
		}
		gd, ok := n.(*ast.GenDecl)
		if !ok || c.insideFunction(gd) {
			return true
		}
		c.handleGenDecl(gd)
		if !o.DisableDecOrderCheck {
			c.handleDecOrder(gd)
		}
		return true
	}
}

func (c *checker) tooLate(t token.Token) (string, bool) {
	for i, name := range c.order {
		if name != t.String() {
			continue
		}
		for _, later := range c.order[i+1:] {
			if c.counts[tokenByName[later]] > 0 {
				return later, false
			}
		}
		return "", true
	}
	return "", true
}

func (c *checker) handleGenDecl(gd *ast.GenDecl) {
	switch gd.Tok {
	case token.TYPE, token.CONST, token.VAR:
	default:
		return
	}
	if c.o.IgnoreUnderscoreVars && declName(gd) == "_" {
		return
	}
	c.counts[gd.Tok]++
	if c.o.DisableDecNumCheck || c.numCheckOff(gd.Tok) || c.counts[gd.Tok] <= 1 {
		return
	}
	c.pass.Report(analysis.Diagnostic{
		Pos:     gd.Pos(),
		Message: fmt.Sprintf("multiple \"%s\" declarations are not allowed; use parentheses instead", gd.Tok.String()),
	})
}

func (c *checker) numCheckOff(t token.Token) bool {
	switch t {
	case token.TYPE:
		return c.o.DisableTypeDecNumCheck
	case token.CONST:
		return c.o.DisableConstDecNumCheck
	default:
		return c.o.DisableVarDecNumCheck
	}
}

func declName(gd *ast.GenDecl) string {
	for _, spec := range gd.Specs {
		if s, ok := spec.(*ast.ValueSpec); ok && len(s.Names) > 0 && s.Names[0] != nil {
			return s.Names[0].Name
		}
	}
	return ""
}

func (c *checker) handleDecOrder(gd *ast.GenDecl) {
	if late, ok := c.tooLate(gd.Tok); !ok {
		c.reportOrder(gd.Pos(), gd.Tok, late)
	}
}

func (c *checker) insideFunction(gd *ast.GenDecl) bool {
	for _, f := range c.funcs {
		if f.start < gd.Pos() && f.end > gd.Pos() {
			return true
		}
	}
	return false
}

func (c *checker) handleFuncDec(fd *ast.FuncDecl) {
	c.funcs = append(c.funcs, funcPos{start: fd.Pos(), end: fd.End()})
	c.counts[token.FUNC]++
	if c.o.DisableDecOrderCheck {
		return
	}
	if late, ok := c.tooLate(token.FUNC); !ok {
		c.reportOrder(fd.Pos(), token.FUNC, late)
	}
}

func (c *checker) reportOrder(pos token.Pos, t token.Token, notAfter string) {
	c.pass.Report(analysis.Diagnostic{
		Pos:     pos,
		Message: fmt.Sprintf("%s must not be placed after %s (desired order: %s)", t.String(), notAfter, c.o.Order),
	})
}
