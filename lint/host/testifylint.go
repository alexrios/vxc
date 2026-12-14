package host

import (
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"github.com/Antonboom/testifylint/analyzer"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/host/internal/shared"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func testifylintLinter(s typedapi.TestifylintSettings) (*analysis.Analyzer, error) {
	probe, err := testifylintBuild(s)
	if err != nil {
		return nil, err
	}
	if _, err := probe.Run(&analysis.Pass{
		Fset:     token.NewFileSet(),
		Pkg:      types.NewPackage("probe", "probe"),
		ResultOf: map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New(nil)},
		Report:   func(analysis.Diagnostic) {},
	}); err != nil {
		return nil, &typedapi.TestifylintError{Err: err}
	}
	return testifylintBuild(s)
}

func testifylintBuild(s typedapi.TestifylintSettings) (*analysis.Analyzer, error) {
	a := analyzer.New()
	values := map[string]string{
		"enable-all":                       strconv.FormatBool(s.EnableAll),
		"disable-all":                      strconv.FormatBool(s.DisableAll),
		"bool-compare.ignore-custom-types": strconv.FormatBool(s.BoolCompare.IgnoreCustomTypes),
		"formatter.check-format-string":    strconv.FormatBool(shared.Or(s.Formatter.CheckFormatString, true)),
		"formatter.require-f-funcs":        strconv.FormatBool(s.Formatter.RequireFFuncs),
		"formatter.require-string-msg":     strconv.FormatBool(shared.Or(s.Formatter.RequireStringMsg, false)),
		"go-require.ignore-http-handlers":  strconv.FormatBool(s.GoRequire.IgnoreHTTPHandlers),
	}
	if len(s.Enable) > 0 {
		values["enable"] = strings.Join(s.Enable, ",")
	}
	if len(s.Disable) > 0 {
		values["disable"] = strings.Join(s.Disable, ",")
	}
	if s.ExpectedActual.Pattern != "" {
		values["expected-actual.pattern"] = s.ExpectedActual.Pattern
	}
	if s.RequireError.FnPattern != "" {
		values["require-error.fn-pattern"] = s.RequireError.FnPattern
	}
	if s.SuiteExtraAssertCall.Mode != "" {
		values["suite-extra-assert-call.mode"] = s.SuiteExtraAssertCall.Mode
	}
	for name, v := range values {
		if err := a.Flags.Set(name, v); err != nil {
			return nil, err
		}
	}
	return a, nil
}
