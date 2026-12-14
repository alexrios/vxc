package findings_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

func TestGocriticUpstreamCheckers(t *testing.T) {
	if !oracletest.Selected(t, "gocritic") {
		return
	}
	fixture := oracletest.Fixture{Dir: oracletest.Testdata("..", "gocritic", "testdata"), Version: "go1.22"}
	dir := fixture.Module(t)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	rules := filepath.Join(dir, "ruleguard", "rules.go")
	custom := func(enable, disable string) map[string]any {
		return map[string]any{"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": rules, "failOn": "all", "enable": enable, "disable": disable}}}
	}
	for _, tc := range []struct {
		name     string
		settings map[string]any
	}{
		{"all", map[string]any{"enable-all": true}},
		{"params", map[string]any{"enable-all": true, "settings": map[string]any{
			"commentedoutcode":      map[string]any{"minlength": 1},
			"rangeExprCopy":         map[string]any{"sizeThreshold": 8, "skipTestFuncs": false},
			"rangeValCopy":          map[string]any{"sizeThreshold": 16, "skipTestFuncs": false},
			"tooManyResultsChecker": map[string]any{"maxResults": 1},
			"truncateCmp":           map[string]any{"skipArchDependent": false},
			"hugeParam":             map[string]any{"sizeThreshold": 8},
			"nestingReduce":         map[string]any{"bodyWidth": 1},
			"unnamedResult":         map[string]any{"checkExported": true},
		}}},
		{"custom", custom("<all>", "")},
		{"filtered", custom("#style,#experimental,sprintfConcat", "dynamicFmtString")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			as, err := typed.Select([]string{"gocritic"})
			if err != nil {
				t.Fatal(err)
			}
			pairs, err := oracletest.Configure(as, map[string]map[string]any{"gocritic": tc.settings})
			if err != nil {
				t.Fatal(err)
			}
			patterns := []string{"./..."}
			if tc.name == "custom" || tc.name == "filtered" {
				patterns = []string{"./ruleguard"}
			}
			verdicts, res := oracletest.CompareIn(t, dir, patterns, fixture.Loader(t, dir), pairs)
			v := verdicts["gocritic"]
			for _, d := range v.Diffs {
				t.Error(d)
			}
			t.Logf("%d diagnostics compared", v.Compared)
			if v.Compared == 0 {
				t.Fatal("no diagnostics compared")
			}
			if tc.name != "all" {
				return
			}
			seen := map[string]bool{}
			for _, f := range res.Findings {
				name, _, _ := strings.Cut(f.Message, ": ")
				if filepath.Base(filepath.Dir(f.Pos.Filename)) == name {
					seen[name] = true
				}
			}
			for _, e := range entries {
				name := e.Name()
				if e.IsDir() && name != "examplepkg" && name != "ruleguard" && !seen[name] {
					t.Errorf("no upstream findings for %s", name)
				}
			}
		})
	}
}
