// Package testifylint ports github.com/Antonboom/testifylint v1.6.4.
package testifylint

import (
	"fmt"
	"go/ast"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/checkers"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const linterName = "testifylint"

type checkerMeta struct {
	name             string
	enabledByDefault bool
}

var registry = []checkerMeta{
	{"float-compare", true},
	{"bool-compare", true},
	{"empty", true},
	{"negative-positive", true},
	{"compares", true},
	{"contains", true},
	{"error-nil", true},
	{"nil-compare", true},
	{"error-is-as", true},
	{"encoded-compare", true},
	{"expected-actual", true},
	{"len", true},
	{"equal-values", true},
	{"regexp", true},
	{"suite-extra-assert-call", true},
	{"suite-dont-use-pkg", true},
	{"useless-assert", true},
	{"formatter", true},
	{"blank-import", true},
	{"go-require", true},
	{"require-error", true},
	{"suite-broken-parallel", true},
	{"suite-method-signature", true},
	{"suite-subtest-run", true},
	{"suite-thelper", false},
}

// Analyzer is the default testifylint analyzer.
var Analyzer = mustConfigure()

func mustConfigure() *analysis.Analyzer {
	a, err := Configure(nil)
	if err != nil {
		panic(err)
	}
	return a
}

// Configure builds the analyzer for the linter settings m.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := decode(m)
	if err != nil {
		return nil, err
	}
	if err := validate(s); err != nil {
		return nil, fmt.Errorf("testifylint settings: %w", err)
	}
	if err := checkerSelection(s); err != nil {
		return nil, fmt.Errorf("testifylint settings: %w", &typedapi.TestifylintError{Err: err})
	}
	return build(s, enabledCheckers(s)), nil
}

func checkerNames(values []string) []string {
	var names []string
	for _, value := range values {
		names = append(names, strings.Split(value, ",")...)
	}
	return names
}

func validate(s typedapi.TestifylintSettings) error {
	enable, disable := checkerNames(s.Enable), checkerNames(s.Disable)
	for _, list := range [][]string{enable, disable} {
		for _, name := range list {
			if !known(name) {
				return fmt.Errorf("unknown checker %q", name)
			}
		}
	}
	if s.ExpectedActual.Pattern != "" {
		if _, err := regexp.Compile(s.ExpectedActual.Pattern); err != nil {
			return err
		}
	}
	if s.RequireError.FnPattern != "" {
		if _, err := regexp.Compile(s.RequireError.FnPattern); err != nil {
			return err
		}
	}
	if s.SuiteExtraAssertCall.Mode != "" {
		if _, err := suiteMode(s.SuiteExtraAssertCall.Mode); err != nil {
			return err
		}
	}
	return nil
}

func checkerSelection(s typedapi.TestifylintSettings) error {
	enable, disable := checkerNames(s.Enable), checkerNames(s.Disable)
	switch {
	case s.EnableAll && s.DisableAll:
		return fmt.Errorf("build checkers: enable-all and disable-all options must not be combined")
	case s.EnableAll && len(enable) > 0:
		return fmt.Errorf("build checkers: enable-all and enable options must not be combined")
	case s.DisableAll && len(disable) > 0:
		return fmt.Errorf("build checkers: disable-all and disable options must not be combined")
	case s.DisableAll && len(enable) == 0:
		return fmt.Errorf("build checkers: all checkers were disabled, but no one checker was enabled: at least one must be enabled")
	}
	for _, name := range disable {
		if slices.Contains(enable, name) {
			return fmt.Errorf("build checkers: checker %q disabled and enabled at one moment", name)
		}
	}
	return nil
}

func known(name string) bool {
	for _, c := range registry {
		if c.name == name {
			return true
		}
	}
	return false
}

func enabledCheckers(s typedapi.TestifylintSettings) []string {
	set := map[string]bool{}
	switch {
	case s.EnableAll:
		for _, c := range registry {
			set[c.name] = true
		}
	case !s.DisableAll:
		for _, c := range registry {
			set[c.name] = c.enabledByDefault
		}
	}
	for _, e := range s.Enable {
		for _, n := range strings.Split(e, ",") {
			if n = strings.TrimSpace(n); n != "" {
				set[n] = true
			}
		}
	}
	for _, d := range s.Disable {
		for _, n := range strings.Split(d, ",") {
			delete(set, strings.TrimSpace(n))
		}
	}
	out := make([]string, 0, len(set))
	for _, c := range registry {
		if set[c.name] {
			out = append(out, c.name)
		}
		delete(set, c.name)
	}
	for n, on := range set {
		if on {
			out = append(out, n)
		}
	}
	return out
}

func build(s typedapi.TestifylintSettings, enabled []string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     linterName,
		Doc:      "Checks usage of github.com/stretchr/testify.",
		URL:      "https://github.com/antonboom/testifylint",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			if !ok {
				return nil, nil
			}
			regular, advanced := checkersFor(s, enabled)
			insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(node ast.Node) {
				call := checkers.NewCallMeta(pass, node.(*ast.CallExpr))
				if call == nil {
					return
				}
				for _, c := range regular {
					if d := c.Check(pass, call); d != nil {
						pass.Report(*d)
						return
					}
				}
			})
			for _, c := range advanced {
				for _, d := range c.Check(pass, insp) {
					pass.Report(d)
				}
			}
			return nil, nil
		},
	}
}

func checkersFor(s typedapi.TestifylintSettings, enabled []string) ([]checkers.RegularChecker, []checkers.AdvancedChecker) {
	var regular []checkers.RegularChecker
	var advanced []checkers.AdvancedChecker
	for _, name := range enabled {
		ch, ok := checkers.Get(name)
		if !ok {
			continue
		}
		switch c := ch.(type) {
		case *checkers.BoolCompare:
			c.SetIgnoreCustomTypes(s.BoolCompare.IgnoreCustomTypes)
		case *checkers.ExpectedActual:
			if s.ExpectedActual.Pattern != "" {
				c.SetExpVarPattern(regexp.MustCompile(s.ExpectedActual.Pattern))
			}
		case *checkers.Formatter:
			c.SetCheckFormatString(orBool(s.Formatter.CheckFormatString, true))
			c.SetRequireFFuncs(s.Formatter.RequireFFuncs)
			c.SetRequireStringMsg(orBool(s.Formatter.RequireStringMsg, false))
		case *checkers.GoRequire:
			c.SetIgnoreHTTPHandlers(s.GoRequire.IgnoreHTTPHandlers)
		case *checkers.RequireError:
			if s.RequireError.FnPattern != "" {
				c.SetFnPattern(regexp.MustCompile(s.RequireError.FnPattern))
			}
		case *checkers.SuiteExtraAssertCall:
			if s.SuiteExtraAssertCall.Mode != "" {
				mode, err := suiteMode(s.SuiteExtraAssertCall.Mode)
				if err == nil {
					c.SetMode(mode)
				}
			}
		}
		switch casted := ch.(type) {
		case checkers.RegularChecker:
			regular = append(regular, casted)
		case checkers.AdvancedChecker:
			advanced = append(advanced, casted)
		}
	}
	return regular, advanced
}

func suiteMode(mode string) (checkers.SuiteExtraAssertCallMode, error) {
	switch mode {
	case "remove":
		return checkers.SuiteExtraAssertCallModeRemove, nil
	case "require":
		return checkers.SuiteExtraAssertCallModeRequire, nil
	default:
		return 0, fmt.Errorf("unexpected suite-extra-assert-call mode %q", mode)
	}
}

func orBool(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func decode(m map[string]any) (typedapi.TestifylintSettings, error) {
	return typedapi.DecodeSettings[typedapi.TestifylintSettings](linterName, m)
}
