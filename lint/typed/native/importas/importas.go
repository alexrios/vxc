// Package importas is vxc's port of the importas linter: it reports imports whose alias differs from the configured one.
package importas

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

type rule struct {
	re    *regexp.Regexp
	alias string
}

type config struct {
	rules          []rule
	noUnaliased    bool
	noExtraAliases bool
}

// Analyzer is importas with no alias rules.
var Analyzer = mustNew(typedapi.ImportasSettings{})

func mustNew(s typedapi.ImportasSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// New returns the analyzer for the settings, or the error of an alias pattern that does not compile.
func New(s typedapi.ImportasSettings) (*analysis.Analyzer, error) {
	c := &config{noUnaliased: s.NoUnaliased, noExtraAliases: s.NoExtraAliases}
	for _, a := range s.Alias {
		if a.Pkg == "" {
			continue
		}
		re, err := regexp.Compile("^" + a.Pkg + "$")
		if err != nil {
			return nil, err
		}
		c.rules = append(c.rules, rule{re, a.Alias})
	}
	return &analysis.Analyzer{
		Name:     "importas",
		Doc:      "Enforces consistent import aliases",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Preorder([]ast.Node{(*ast.ImportSpec)(nil)}, func(n ast.Node) {
				c.visit(pass, n.(*ast.ImportSpec))
			})
			return nil, nil
		},
	}, nil
}

// Configure builds the analyzer from a linters.settings.importas entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ImportasSettings]("importas", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

func (c *config) aliasFor(path string) (string, bool) {
	for _, r := range c.rules {
		if r.re.MatchString(path) {
			str := r.re.FindString(path)
			if str == "" {
				return "", false
			}
			return r.re.ReplaceAllString(str, r.alias), true
		}
	}
	return "", false
}

func (c *config) visit(pass *analysis.Pass, node *ast.ImportSpec) {
	if !c.noUnaliased && node.Name == nil {
		return
	}
	alias := ""
	if node.Name != nil {
		alias = node.Name.String()
	}
	if alias == "." || strings.HasPrefix(alias, "_") {
		return
	}
	path, err := strconv.Unquote(node.Path.Value)
	if err != nil {
		pass.Reportf(node.Pos(), "import not quoted")
	}
	if required, exists := c.aliasFor(path); exists && required != alias {
		message := fmt.Sprintf("import %q imported as %q but must be %q according to config", path, alias, required)
		if alias == "" {
			message = fmt.Sprintf("import %q imported without alias but must be with alias %q according to config", path, required)
		}
		pass.Report(analysis.Diagnostic{
			Pos: node.Pos(), End: node.End(), Message: message,
			SuggestedFixes: []analysis.SuggestedFix{{Message: "Use correct alias", TextEdits: edits(node, pass.TypesInfo.Uses, path, required)}},
		})
	} else if !exists && c.noExtraAliases {
		pass.Report(analysis.Diagnostic{
			Pos: node.Pos(), End: node.End(), Message: fmt.Sprintf("import %q has alias %q which is not part of config", path, alias),
			SuggestedFixes: []analysis.SuggestedFix{{Message: "remove alias", TextEdits: edits(node, pass.TypesInfo.Uses, path, "")}},
		})
	}
}

func edits(node ast.Node, uses map[*ast.Ident]types.Object, importPath, required string) []analysis.TextEdit {
	importLine := strconv.Quote(importPath)
	if required != "" {
		importLine = required + " " + importLine
	}
	result := []analysis.TextEdit{{Pos: node.Pos(), End: node.End(), NewText: []byte(importLine)}}
	replacement := required
	if required == "" {
		parts := strings.Split(importPath, "/")
		replacement = parts[len(parts)-1]
	}
	for use, obj := range uses {
		pkgName, ok := obj.(*types.PkgName)
		if !ok || pkgName.Pos() != node.Pos() {
			continue
		}
		pos, end, text := use.Pos(), use.End(), replacement
		if replacement == "." {
			text, end = "", end+1
		}
		result = append(result, analysis.TextEdit{Pos: pos, End: end, NewText: []byte(text)})
	}
	slices.SortFunc(result[1:], func(a, b analysis.TextEdit) int { return cmp.Compare(a.Pos, b.Pos) })
	return result
}
