package mirror

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"strings"
)

type checker struct {
	violations []violation
	packages   map[string][]int
	info       *types.Info
	fset       *token.FileSet
}

func newChecker(info *types.Info, fset *token.FileSet, tables ...[]violation) *checker {
	c := &checker{packages: make(map[string][]int), info: info, fset: fset}
	for _, table := range tables {
		c.register(table)
	}
	return c
}

func (c *checker) register(table []violation) {
	for _, v := range table {
		c.violations = append(c.violations, v)
		if len(v.structName) > 0 {
			c.registerIndex(v.pkg + "." + v.structName)
		}
		c.registerIndex(v.pkg)
	}
}

func (c *checker) registerIndex(pkg string) {
	c.packages[pkg] = append(c.packages[pkg], len(c.violations)-1)
}

func (c *checker) match(pkg, name string) *violation {
	matches := c.matches(pkg, name)
	if len(matches) == 0 {
		return nil
	}
	return matches[0]
}

func (c *checker) matches(pkg, name string) []*violation {
	var matches []*violation
	checkStruct := strings.Contains(pkg, ".")

	for _, idx := range c.packages[pkg] {
		v := c.violations[idx]
		if v.caller != name {
			continue
		}
		if checkStruct == (len(v.structName) == 0) {
			continue
		}
		matches = append(matches, &v)
	}

	return matches
}

func (c *checker) handle(v *violation, ce *ast.CallExpr) (map[int]ast.Expr, bool) {
	found := map[int]ast.Expr{}

	for _, i := range v.args {
		if i >= len(ce.Args) {
			continue
		}

		call, ok := ce.Args[i].(*ast.CallExpr)
		if !ok {
			continue
		}

		if !c.callConverts(call) {
			continue
		}

		if len(call.Args) == 0 {
			continue
		}

		if normalType(c.typeOf(call.Args[0])) != v.argType() {
			continue
		}

		found[i] = call.Args[0]
	}

	return found, len(found) == len(v.args)
}

func (c *checker) callConverts(ce *ast.CallExpr) bool {
	switch ce.Fun.(type) {
	case *ast.ArrayType, *ast.Ident:
		res := c.typeOf(ce.Fun)
		return res == typeBytes || res == typeStrings
	}

	return false
}

func (c *checker) typeOf(node ast.Expr) string {
	if t := c.info.TypeOf(node); t != nil {
		return t.String()
	}

	if tv, ok := c.info.Types[node]; ok {
		return tv.Type.Underlying().String()
	}

	return ""
}

func (c *checker) printNode(node ast.Node) []byte {
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, c.fset, node)
	return buf.Bytes()
}

func normalType(s string) string {
	if s == typeUntypedRune {
		return typeRune
	}
	return s
}
