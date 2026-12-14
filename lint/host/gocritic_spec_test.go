package host_test

import (
	"bytes"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host/internal/shared"
)

func runGocriticOnSource(t *testing.T, settings map[string]any, src string) ([]string, error) {
	t.Helper()
	a, err := gocritic(t, settings)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.Default()}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits:  map[ast.Node]types.Object{},
		Scopes:     map[ast.Node]*types.Scope{},
	}
	pkg, err := conf.Check("p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	pass := &analysis.Pass{
		Analyzer:   a,
		Fset:       fset,
		Files:      []*ast.File{f},
		Pkg:        pkg,
		TypesInfo:  info,
		TypesSizes: types.SizesFor("gc", "amd64"),
		Report: func(d analysis.Diagnostic) {
			msgs = append(msgs, d.Message)
		},
	}
	if _, err := a.Run(pass); err != nil {
		t.Fatal(err)
	}
	return msgs, nil
}

func TestGocriticSpecExamples(t *testing.T) {
	t.Run("disabled tag overrides enabled check", func(t *testing.T) {
		src := `package p
type big [128]byte
func f(b big) int { return len(b) }
`
		msgs, err := runGocriticOnSource(t, map[string]any{
			"enabled-checks": []any{"hugeParam"},
			"disabled-tags":  []any{"performance"},
		}, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			if strings.HasPrefix(m, "hugeParam:") {
				t.Errorf("hugeParam should be disabled by disabled-tags performance, got %q", m)
			}
		}
	})

	t.Run("unknown param on check without params", func(t *testing.T) {
		_, err := gocritic(t, map[string]any{
			"settings": map[string]any{"appendAssign": map[string]any{"nope": 1}},
		})
		want := `cannot set parameter "nope" on checker "appendAssign" because it takes no parameters`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
	})

	t.Run("float64 integer param accepted and non-integral rejected", func(t *testing.T) {
		src := `package p
type big [128]byte
func f(b big) int { return len(b) }
`
		msgs, err := runGocriticOnSource(t, map[string]any{
			"enabled-checks": []any{"hugeParam"},
			"settings":       map[string]any{"hugeparam": map[string]any{"sizethreshold": float64(8)}},
		}, src)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, m := range msgs {
			if strings.Contains(m, "hugeParam: b is heavy (128 bytes)") {
				found = true
			}
		}
		if !found {
			t.Errorf("expected hugeParam diagnostic, got %v", msgs)
		}
		if _, err := gocritic(t, map[string]any{
			"enabled-checks": []any{"hugeParam"},
			"settings":       map[string]any{"hugeParam": map[string]any{"sizeThreshold": 8.5}},
		}); err == nil || !strings.Contains(err.Error(), "want an integer") {
			t.Errorf("non-integral float err = %v, want integer error", err)
		}
	})

	t.Run("wrong bool and string parameter types rejected", func(t *testing.T) {
		if _, err := gocritic(t, map[string]any{
			"enabled-checks": []any{"hugeParam"},
			"settings":       map[string]any{"hugeParam": map[string]any{"sizeThreshold": true}},
		}); err == nil || !strings.Contains(err.Error(), "want an integer") {
			t.Errorf("err = %v, want integer error", err)
		}
		if _, err := gocritic(t, map[string]any{
			"enabled-checks": []any{"ruleguard"},
			"settings":       map[string]any{"ruleguard": map[string]any{"rules": 123}},
		}); err == nil || !strings.Contains(err.Error(), "want a string") {
			t.Errorf("err = %v, want string error", err)
		}
		if _, err := gocritic(t, map[string]any{
			"enabled-checks": []any{"ifElseChain"},
			"settings":       map[string]any{"ifElseChain": map[string]any{"minThreshold": "no"}},
		}); err == nil || !strings.Contains(err.Error(), "want an integer") {
			t.Errorf("err = %v, want integer error", err)
		}
		if _, err := gocritic(t, map[string]any{
			"enabled-checks": []any{"captLocal"},
			"settings":       map[string]any{"captLocal": map[string]any{"paramsOnly": "yes"}},
		}); err == nil || !strings.Contains(err.Error(), "want a boolean") {
			t.Errorf("err = %v, want boolean error", err)
		}
	})
}

func TestGocriticIntegerParamBounds(t *testing.T) {
	config := func(value float64) error {
		_, err := gocritic(t, map[string]any{
			"enabled-checks": []any{"hugeParam"},
			"settings":       map[string]any{"hugeParam": map[string]any{"sizeThreshold": value}},
		})
		return err
	}
	lower := float64(math.MinInt)
	if err := config(lower); err != nil {
		t.Fatalf("smallest int should be accepted: %v", err)
	}
	for _, v := range []float64{-lower, math.Nextafter(lower, math.Inf(-1)), math.Inf(1), math.NaN()} {
		if err := config(v); err == nil || !strings.Contains(err.Error(), "want an integer") {
			t.Errorf("sizeThreshold=%v: got %v, want an integer error", v, err)
		}
	}
}

func TestGocriticRestoresAliasedParameters(t *testing.T) {
	const src = `package p
type big [40]byte
func f(b big) int { return len(b) }
`
	run := func(params map[string]any) {
		t.Helper()
		settings := map[string]any{"disable-all": true, "enabled-checks": []any{"hugeParam"}}
		if params != nil {
			settings["settings"] = map[string]any{"hugeParam": params}
		}
		msgs, err := runGocriticOnSource(t, settings, src)
		if err != nil || len(msgs) != 0 {
			t.Fatalf("settings %v: got messages %v, error %v; want no findings", settings, msgs, err)
		}
	}
	run(nil)
	run(map[string]any{"sizeThreshold": 8, "sizethreshold": 800})
	run(nil)
}

func TestGocriticWarnsAboutParametersForInactiveChecker(t *testing.T) {
	var warnings bytes.Buffer
	old := shared.Warnings
	shared.Warnings = &warnings
	t.Cleanup(func() { shared.Warnings = old })
	_, err := gocritic(t, map[string]any{
		"settings": map[string]any{"hugeParam": map[string]any{"sizeThreshold": 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `level=warning msg="[linters_context] hugeParam: settings were provided for disabled check \"gocritic\""`
	if !strings.Contains(warnings.String(), want) {
		t.Errorf("warnings = %q, want %q", warnings.String(), want)
	}
}
