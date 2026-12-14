// Package nosprintfhostport is the nosprintfhostport analyzer of github.com/stbenjam/no-sprintf-host-port v0.3.1, owned by
// vxc: it reports URLs with a host and port built by fmt.Sprintf instead of net.JoinHostPort.
package nosprintfhostport

import (
	"errors"
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports the fmt.Sprintf calls that build a scheme://host:port URL.
var Analyzer = &analysis.Analyzer{
	Name:     "nosprintfhostport",
	Doc:      "Checks for misuse of Sprintf to construct a host with port in a URL.",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(node ast.Node) {
		callExpr := node.(*ast.CallExpr)
		if p, f, ok := getCallExprFunction(callExpr); ok && p == "fmt" && f == "Sprintf" {
			if err := checkForHostPortConstruction(callExpr); err != nil {
				pass.Reportf(node.Pos(), "%s", err.Error())
			}
		}
	})
	return nil, nil
}

func getCallExprFunction(callExpr *ast.CallExpr) (pkg string, fn string, result bool) {
	selector, ok := callExpr.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	gopkg, ok := selector.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	return gopkg.Name, selector.Sel.Name, true
}

func getStringLiteral(args []ast.Expr, pos int) (string, bool) {
	if len(args) < pos+1 {
		return "", false
	}
	fsRaw, ok := args[pos].(*ast.BasicLit)
	if !ok {
		return "", false
	}
	if fsRaw.Kind == token.STRING && len(fsRaw.Value) >= 2 {
		return fsRaw.Value[1 : len(fsRaw.Value)-1], true
	} else {
		return "", false
	}
}

func checkForHostPortConstruction(sprintf *ast.CallExpr) error {
	fs, ok := getStringLiteral(sprintf.Args, 0)
	if !ok {
		return nil
	}
	regexes := []*regexp.Regexp{
		regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+-.]*://%s:[^@]*$`),
		regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+-.]*://[^/]*@%s:.*$`),
	}
	for idx, re := range regexes {
		if !re.MatchString(fs) {
			continue
		}
		if idx == 0 && len(sprintf.Args) <= 3 {
			arg, ok := getStringLiteral(sprintf.Args, 1)
			if ok && !strings.Contains(arg, ":") {
				continue
			}
		}
		return errors.New("host:port in url should be constructed with net.JoinHostPort and not directly with fmt.Sprintf")
	}
	return nil
}
