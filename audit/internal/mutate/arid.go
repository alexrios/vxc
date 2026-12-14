package mutate

import (
	"go/ast"
	"strings"
	"unicode"
)

var aridOwners = map[string]bool{
	"log": true, "logs": true, "logger": true, "loggers": true, "logging": true,
	"slog": true, "zap": true, "logrus": true, "zerolog": true, "klog": true, "glog": true,
	"metrics": true, "metric": true, "prometheus": true, "otel": true,
}

var aridSpanMethods = map[string]bool{"End": true, "SetAttributes": true}

var stringerMethods = map[string]bool{"String": true, "Error": true, "GoString": true}

func aridStmt(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ExprStmt:
		return aridCall(s.X)
	case *ast.DeferStmt:
		return aridCall(s.Call)
	}
	return false
}

func aridFunc(fn *ast.FuncDecl) bool {
	if fn.Body == nil || len(fn.Body.List) == 0 {
		return false
	}
	if stringer(fn) {
		return true
	}
	for _, s := range fn.Body.List {
		if !aridStmt(s) {
			return false
		}
	}
	return true
}

func stringer(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || !stringerMethods[fn.Name.Name] || len(fn.Body.List) != 1 {
		return false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && isIdent(sel.X, "fmt") && sel.Sel.Name == "Sprintf"
}

func aridCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name == "panic"
	case *ast.SelectorExpr:
		return aridSelector(fun, call)
	}
	return false
}

func aridSelector(sel *ast.SelectorExpr, call *ast.CallExpr) bool {
	if isIdent(sel.X, "fmt") {
		return fmtCall(sel, call)
	}
	words := receiverWords(sel.X)
	if hasAny(words, aridOwners) {
		return true
	}
	return aridSpanMethods[sel.Sel.Name] && hasAny(words, map[string]bool{"span": true})
}

func fmtCall(sel *ast.SelectorExpr, call *ast.CallExpr) bool {
	switch sel.Sel.Name {
	case "Print", "Println", "Printf":
		return true
	case "Fprint", "Fprintln", "Fprintf":
		return len(call.Args) > 0 && stdStream(call.Args[0])
	}
	return false
}

func stdStream(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && isIdent(sel.X, "os") && (sel.Sel.Name == "Stderr" || sel.Sel.Name == "Stdout")
}

func receiverWords(e ast.Expr) []string {
	switch e := e.(type) {
	case *ast.Ident:
		return splitWords(e.Name)
	case *ast.SelectorExpr:
		return append(receiverWords(e.X), splitWords(e.Sel.Name)...)
	case *ast.CallExpr:
		return receiverWords(e.Fun)
	case *ast.IndexExpr:
		return receiverWords(e.X)
	case *ast.ParenExpr:
		return receiverWords(e.X)
	case *ast.StarExpr:
		return receiverWords(e.X)
	}
	return nil
}

func splitWords(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])) {
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

func hasAny(words []string, set map[string]bool) bool {
	for _, w := range words {
		if set[w] {
			return true
		}
	}
	return false
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}
