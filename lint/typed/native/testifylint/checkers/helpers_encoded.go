package checkers

import (
	"go/ast"
	"go/token"
	"regexp"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
)

var (
	wordsRe = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`[A-Z]+(?:[a-z]*|$)|[a-z]+`)
	})
	jsonIdentRe = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`json|JSON|Json`)
	})
	yamlWordRe = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`yaml|YAML|Yaml|^(yml|YML|Yml)$`)
	})
)

func isJSONStyleExpr(pass *analysis.Pass, e ast.Expr) bool {
	if isIdentNamedAfterPattern(jsonIdentRe(), e) {
		return hasBytesType(pass, e) || hasStringType(pass, e)
	}

	if t, ok := pass.TypesInfo.Types[e]; ok && t.Value != nil {
		return analysisutil.IsJSONLike(t.Value.String())
	}

	if bl, ok := e.(*ast.BasicLit); ok {
		return bl.Kind == token.STRING && analysisutil.IsJSONLike(bl.Value)
	}

	if args, ok := isFmtSprintfCall(pass, e); ok {
		return isJSONStyleExpr(pass, args[0])
	}

	return false
}

func isYAMLStyleExpr(pass *analysis.Pass, e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && (hasBytesType(pass, e) || hasStringType(pass, e)) && hasWordAfterPattern(id.Name, yamlWordRe())
}

func hasWordAfterPattern(s string, re *regexp.Regexp) bool {
	for _, w := range splitIntoWords(s) {
		if re.MatchString(w) {
			return true
		}
	}
	return false
}

func splitIntoWords(s string) []string {
	return wordsRe().FindAllString(s, -1)
}
