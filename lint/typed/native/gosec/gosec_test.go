package gosec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/packages"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

const samples = "../testdata/upstream/gosec/go1.26"

type sample struct {
	Dir    string         `json:"dir"`
	Rule   string         `json:"rule"`
	Errors int            `json:"errors"`
	Config map[string]any `json:"config"`
}

func readSamples(t *testing.T) []sample {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(samples, "samples.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out []sample
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func loadSamples(t *testing.T) []*packages.Package {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(samples)); err != nil {
		t.Fatal(err)
	}
	extra, err := os.ReadFile(filepath.Join(dir, "go.mod.extra"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append([]byte("module example.com\n\ngo 1.26\n"), extra...), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadAllSyntax | packages.NeedModule, Dir: dir, Env: append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		for _, e := range p.Errors {
			t.Errorf("%s: %v", p.PkgPath, e)
		}
	}
	return pkgs
}

type outcome struct {
	diags []string
	err   error
}

func TestUpstreamSamplesReportTheirErrorsRuleByRule(t *testing.T) {
	t.Parallel()
	byDir := map[string][]sample{}
	all := readSamples(t)
	for _, s := range all {
		byDir["example.com/"+s.Dir] = append(byDir["example.com/"+s.Dir], s)
	}
	var mu sync.Mutex
	got := map[string]outcome{}
	probe := &analysis.Analyzer{
		Name:     "samples",
		Doc:      "runs gosec with the rule and the config of each upstream sample of the package",
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			for _, s := range byDir[pass.Pkg.Path()] {
				var o outcome
				conf, err := config(s.Config)
				if err == nil {
					shadow := *pass
					shadow.Analyzer = newAnalyzer(conf, []string{s.Rule}, nil, issue.Low, issue.Low)
					shadow.Report = func(d analysis.Diagnostic) {
						o.diags = append(o.diags, pass.Fset.Position(d.Pos).String()+": "+d.Message)
					}
					_, err = shadow.Analyzer.Run(&shadow)
				}
				o.err = err
				mu.Lock()
				got[s.Dir+" "+s.Rule] = o
				mu.Unlock()
			}
			return nil, nil
		},
	}
	g, err := checker.Analyze([]*analysis.Analyzer{probe}, loadSamples(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, act := range g.Roots {
		if act.Err != nil {
			t.Errorf("%s: %v", act.Package.PkgPath, act.Err)
		}
	}
	for _, s := range all {
		if s.Rule == "G601" {
			continue
		}
		o, ok := got[s.Dir+" "+s.Rule]
		switch {
		case !ok:
			t.Errorf("%s: %s did not run", s.Dir, s.Rule)
		case o.err != nil:
			t.Errorf("%s: %s: %v", s.Dir, s.Rule, o.err)
		case len(o.diags) != s.Errors:
			t.Errorf("%s: %s reported %d issues, upstream's sample expects %d:\n%s", s.Dir, s.Rule, len(o.diags), s.Errors, strings.Join(o.diags, "\n"))
		}
	}
}

func TestConfigureRejectsRuleConfigsThatWouldPanicInRun(t *testing.T) {
	t.Parallel()
	for _, c := range []map[string]any{
		{"G101": nil},
		{"G101": "(?i)secret"},
		{"g111": []any{"x"}},
		{"G101": map[string]any{"pattern": "("}},
		{"G111": map[string]any{"pattern": "[a-"}},
		{"G117": map[string]any{"pattern": "["}},
		{"global": "on"},
	} {
		if _, err := Configure(map[string]any{"config": c}); err == nil {
			t.Errorf("config %v was accepted", c)
		}
	}
	for _, c := range []map[string]any{
		{"G101": map[string]any{"pattern": "(?i)example"}},
		{"G111": map[string]any{}},
		{"G117": "ignored"},
		{"G117": map[string]any{"pattern": ""}},
	} {
		if _, err := Configure(map[string]any{"config": c}); err != nil {
			t.Errorf("config %v: %v", c, err)
		}
	}
}

func TestConfigureRejectsANegativeConcurrency(t *testing.T) {
	t.Parallel()
	if _, err := Configure(map[string]any{"concurrency": -1}); err == nil {
		t.Error("a negative concurrency was accepted")
	}
}
