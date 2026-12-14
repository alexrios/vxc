package revive_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	hostrevive "github.com/versatile-sh/vxc/lint/host/revive"
	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native/revive"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/rules"
)

var variants = []struct {
	name     string
	settings map[string]any
}{
	{"default", nil},
	{"default-rules", map[string]any{"enable-default-rules": true}},
	{"all-rules", map[string]any{"enable-all-rules": true}},
	{"ported-rules", portedSettings()},
	{"arguments", map[string]any{"confidence": 0.1, "rules": []any{
		map[string]any{"name": "add-constant", "arguments": []any{map[string]any{"maxLitCount": "1", "allowInts": "0,1"}}},
		map[string]any{"name": "argument-limit", "arguments": []any{2}},
		map[string]any{"name": "banned-characters", "arguments": []any{"_"}},
		map[string]any{"name": "comments-density", "arguments": []any{50}},
		map[string]any{"name": "enforce-map-style", "arguments": []any{"make"}},
		map[string]any{"name": "enforce-repeated-arg-type-style", "arguments": []any{"full"}},
		map[string]any{"name": "enforce-slice-style", "arguments": []any{"nil"}},
		map[string]any{"name": "file-header", "arguments": []any{"Copyright"}},
		map[string]any{"name": "file-length-limit", "arguments": []any{map[string]any{"max": 20, "skipComments": true}}},
		map[string]any{"name": "imports-blocklist", "arguments": []any{"fmt"}},
		map[string]any{"name": "package-directory-mismatch", "arguments": []any{map[string]any{"ignoreDirectories": []any{}}}},
		map[string]any{"name": "string-format", "arguments": []any{[]any{"fmt.Printf[0]", "/^[A-Z]/"}}},
		map[string]any{"name": "struct-tag", "arguments": []any{"json,inline", "!yaml"}},
		map[string]any{"name": "unhandled-error", "arguments": []any{"fmt.*"}, "exclude": []any{"TEST"}},
	}}},
}

func portedSettings() map[string]any {
	var enabled []any
	for _, name := range rules.Names() {
		enabled = append(enabled, map[string]any{"name": name})
	}
	return map[string]any{"rules": enabled, "confidence": 0.1}
}

func fixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "upstream", "revive", "go1.24"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

var nativeRevive = typed.Registry["revive"]
var hostedRevive = oracletest.Hosted([]typed.Analyzer{nativeRevive})[0]

func run(t *testing.T, dir string, settings map[string]any, analyzer typed.Analyzer, workers int) typed.Result {
	t.Helper()
	as := []typed.Analyzer{analyzer}
	if settings != nil {
		var err error
		if as, err = typed.Configure(as, map[string]map[string]any{"revive": settings}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := typed.Run(t.Context(), typed.Options{
		Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.GoList{},
		Levers: typed.AllLevers(), Workers: workers,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func render(res typed.Result) []string {
	var out []string
	for _, f := range res.Findings {
		out = append(out, fmt.Sprintf("%s:%d:%d %v %s %s", f.Pos.Filename, f.Pos.Line, f.Pos.Column, f.Lines, f.Rule, f.Message))
	}
	slices.Sort(out)
	return out
}

func TestNativeReportsWhatTheHostedReviveReports(t *testing.T) {
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			dir := fixtures(t)
			hostedWorkers := 0
			if v.name == "arguments" {
				hostedWorkers = 1
			}
			native, hosted := render(run(t, dir, v.settings, nativeRevive, 0)), render(run(t, dir, v.settings, hostedRevive, hostedWorkers))
			if len(hosted) == 0 {
				t.Fatal("the hosted revive reported nothing on the fixtures")
			}
			if !slices.Equal(native, hosted) {
				t.Errorf("native and hosted differ: native %d findings, hosted %d", len(native), len(hosted))
				for _, d := range minus(hosted, native) {
					t.Errorf("only hosted: %s", d)
				}
				for _, d := range minus(native, hosted) {
					t.Errorf("only native: %s", d)
				}
			}
			t.Logf("%s: %d findings", v.name, len(hosted))
		})
	}
}

func minus(a, b []string) []string {
	var out []string
	for _, s := range a {
		if i := slices.Index(b, s); i >= 0 {
			b = slices.Delete(slices.Clone(b), i, i+1)
			continue
		}
		out = append(out, s)
	}
	return out
}

func TestEveryPortedRuleAnswersToItsRevivePlan(t *testing.T) {
	want := hostrevive.RuleNames()
	slices.Sort(want)
	if got := rules.Names(); !slices.Equal(got, want) {
		t.Fatalf("native rules %v, hosted rules %v", got, want)
	}
	for _, name := range rules.Names() {
		r, ok := rules.New(name)
		if !ok || r.Name() != name {
			t.Errorf("rule %q is registered under a different name", name)
		}
	}
	if revive.Analyzer == nil {
		t.Fatal("no default analyzer")
	}
}

func TestAllConfigurationsRunNatively(t *testing.T) {
	for _, v := range variants {
		a, err := revive.Configure(v.settings)
		if err != nil {
			t.Fatal(err)
		}
		if name := runtime.FuncForPC(reflect.ValueOf(a.Run).Pointer()).Name(); !strings.Contains(name, "native/revive") {
			t.Errorf("%s runs %s instead of the native port", v.name, name)
		}
	}
}
