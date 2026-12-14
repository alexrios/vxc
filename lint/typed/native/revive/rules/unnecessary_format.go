package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UnnecessaryFormatRule spots calls to formatting functions without leveraging formatting directives.
type UnnecessaryFormatRule struct{}

// Apply applies the rule to given file.
func (r *UnnecessaryFormatRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that looks for formatting calls that need no directives.
func (r *UnnecessaryFormatRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	walker := lintUnnecessaryFormat{
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the rule name.
func (*UnnecessaryFormatRule) Name() string {
	return "unnecessary-format"
}

type lintUnnecessaryFormat struct {
	onFailure func(lint.Failure)
}

type formattingSpec struct {
	formatArgPosition byte
	alternative       string
}

var formattingFuncs = sync.OnceValue(func() map[string]formattingSpec {
	return map[string]formattingSpec{
		"fmt.Appendf": {1, `"fmt.Append"`},
		"fmt.Errorf":  {0, `"errors.New"`},
		"fmt.Fprintf": {1, `"fmt.Fprint"`},
		"fmt.Fscanf":  {1, `"fmt.Fscan" or "fmt.Fscanln"`},
		"fmt.Printf":  {0, `"fmt.Print" or "fmt.Println"`},
		"fmt.Scanf":   {0, `"fmt.Scan"`},
		"fmt.Sprintf": {0, `"fmt.Sprint" or just the string itself"`},
		"fmt.Sscanf":  {1, `"fmt.Sscan"`},

		"log.Fatalf": {0, `"log.Fatal"`},
		"log.Panicf": {0, `"log.Panic"`},
		"log.Printf": {0, `"log.Print"`},

		"logger.Fatalf": {0, `"logger.Fatal"`},
		"logger.Panicf": {0, `"logger.Panic"`},
		"logger.Printf": {0, `"logger.Print"`},

		"t.Errorf": {0, `"t.Error"`},
		"t.Fatalf": {0, `"t.Fatal"`},
		"t.Logf":   {0, `"t.Log"`},
		"t.Skipf":  {0, `"t.Skip"`},

		"b.Errorf": {0, `"b.Error"`},
		"b.Fatalf": {0, `"b.Fatal"`},
		"b.Logf":   {0, `"b.Log"`},
		"b.Skipf":  {0, `"b.Skip"`},

		"f.Errorf": {0, `"f.Error"`},
		"f.Fatalf": {0, `"f.Fatal"`},
		"f.Logf":   {0, `"f.Log"`},
		"f.Skipf":  {0, `"f.Skip"`},

		"trace.Logf": {2, `"trace.Log"`},
	}
})

func (w *lintUnnecessaryFormat) Visit(n ast.Node) ast.Visitor {
	ce, ok := n.(*ast.CallExpr)
	if !ok || len(ce.Args) < 1 {
		return w
	}

	funcName := astutils.GoFmt(ce.Fun)
	spec, ok := formattingFuncs()[funcName]
	if !ok {
		return w
	}

	pos := int(spec.formatArgPosition)
	if len(ce.Args) <= pos {
		return w
	}

	lit, ok := ce.Args[pos].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return w
	}

	format, err := strconv.Unquote(lit.Value)
	if err != nil || strings.Contains(format, "%") {
		return w
	}

	failure := lint.Failure{
		Category:   lint.FailureCategoryOptimization,
		Node:       ce.Fun,
		Confidence: 0.8,
		Failure:    fmt.Sprintf("unnecessary use of formatting function %q, you can replace it with %s", funcName, spec.alternative),
	}

	w.onFailure(failure)

	return w
}
