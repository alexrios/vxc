package ginkgolinter

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/versatile-sh/vxc/lint/host"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestMain(m *testing.M) {
	cmd := exec.Command("go", "mod", "download")
	cmd.Dir = "testdata/a"
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go mod download in testdata/a: %v\n%s", err, out)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func hosted(t *testing.T, settings map[string]any) *analysis.Analyzer {
	t.Helper()
	for _, l := range host.Linters {
		if l.Name == linterName {
			a, err := l.Configure(settings)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
	}
	t.Fatal("missing hosted ginkgolinter")
	return nil
}

func TestConfigureStaysNative(t *testing.T) {
	for _, m := range []map[string]any{nil, {"suppress-len-assertion": true}, {"force-tonot": true, "forbid-focus-container": true}} {
		a, err := Configure(m)
		if err != nil {
			t.Fatalf("Configure(%v): %v", m, err)
		}
		if a.Run == nil {
			t.Fatalf("Configure(%v) has no run function", m)
		}
		if a.Name != linterName {
			t.Fatalf("Configure(%v) named %q", m, a.Name)
		}
	}
}

func TestAnalyzerIsNativeDefault(t *testing.T) {
	if Analyzer.Name != linterName || Analyzer.Run == nil {
		t.Fatalf("Analyzer named %q", Analyzer.Name)
	}
}

func canonicalFindings(results []*analysistest.Result) []string {
	var out []string
	for _, r := range results {
		fset := r.Pass.Fset
		for _, d := range r.Diagnostics {
			p := fset.Position(d.Pos)
			out = append(out, fmt.Sprintf("%s/%s:%d:%d %s", r.Pass.Pkg.Path(), filepath.Base(p.Filename), p.Line, p.Column, d.Message))
			for _, f := range d.SuggestedFixes {
				out = append(out, "  fix: "+f.Message)
				for _, e := range f.TextEdits {
					s, end := fset.Position(e.Pos), fset.Position(e.End)
					out = append(out, fmt.Sprintf("    edit %s:%d-%d %q", filepath.Base(s.Filename), s.Offset, end.Offset, e.NewText))
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

func requireSameFindings(t *testing.T, native, hosted *analysis.Analyzer, dir, pkg string) {
	t.Helper()
	got := canonicalFindings(analysistest.Run(t, dir, native, pkg))
	want := canonicalFindings(analysistest.Run(t, dir, hosted, pkg))
	if len(want) == 0 {
		t.Fatalf("%s: the hosted analyzer reports nothing", pkg)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: native findings or fixes differ from hosted\nnative:\n%v\nhosted:\n%v", pkg, got, want)
	}
}

const fixtureChunk = 6

func TestFixtureComparisonStaysBounded(t *testing.T) {
	t.Parallel()
	if fixtureChunk < 1 || fixtureChunk > 6 {
		t.Fatalf("fixtureChunk = %d, want 1..6 so the -race comparison stays under the 16 GB runner limit", fixtureChunk)
	}
	src, err := os.ReadFile("ginkgolinter_test.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "\nfunc TestUpstreamFixturesMatchHosted(")
	end := strings.Index(body, "\ntype capture struct")
	if start < 0 || end < start {
		t.Fatal("cannot locate TestUpstreamFixturesMatchHosted")
	}
	fixtures := body[start:end]
	if strings.Contains(fixtures, "t.Parallel()") {
		t.Error("TestUpstreamFixturesMatchHosted must stay serial: parallel fixtures hold every type-checked package at once")
	}
	if !strings.Contains(fixtures, "slices.Chunk(pkgs, fixtureChunk)") {
		t.Error("the comparison must iterate slices.Chunk(pkgs, fixtureChunk) so only one chunk of results is alive")
	}
}

func TestUpstreamFixturesMatchHosted(t *testing.T) {
	dir, err := filepath.Abs("testdata/a")
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []string
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return err
		}
		rel, err := filepath.Rel(dir, filepath.Dir(path))
		if err != nil {
			return err
		}
		pkg := "a"
		if rel != "." {
			pkg = "a/" + filepath.ToSlash(rel)
		}
		if !slices.Contains(pkgs, pkg) {
			pkgs = append(pkgs, pkg)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(pkgs)
	compare := func(t *testing.T, m map[string]any, pkgs ...string) int {
		t.Helper()
		nativeAnalyzer, err := Configure(m)
		if err != nil {
			t.Fatal(err)
		}
		hostedAnalyzer := hosted(t, m)
		total := 0
		for chunk := range slices.Chunk(pkgs, fixtureChunk) {
			got := canonicalFindings(analysistest.Run(&capture{T: t}, dir, nativeAnalyzer, chunk...))
			want := canonicalFindings(analysistest.Run(&capture{T: t}, dir, hostedAnalyzer, chunk...))
			if !slices.Equal(got, want) {
				t.Fatalf("native findings or fixes differ from hosted\nnative:\n%v\nhosted:\n%v", got, want)
			}
			total += len(want)
			debug.FreeOSMemory()
		}
		return total
	}
	var compared atomic.Int64
	t.Run("default", func(t *testing.T) {
		compared.Add(int64(compare(t, nil, pkgs...)))
	})
	t.Run("suppress nil only", func(t *testing.T) {
		compared.Add(int64(compare(t, map[string]any{"suppress-nil-assertion": true}, "a/errnil", "a/nil")))
	})
	t.Run("suppress all", func(t *testing.T) {
		compared.Add(int64(compare(t, map[string]any{
			"suppress-len-assertion": true, "suppress-nil-assertion": true,
			"suppress-err-assertion": true, "suppress-compare-assertion": true,
			"suppress-async-assertion": true, "suppress-type-compare-assertion": true,
			"allow-havelen-zero": true,
		}, pkgs...)))
	})
	for _, c := range []struct {
		pkg string
		m   map[string]any
	}{
		{"a/configlen", map[string]any{"suppress-len-assertion": true}},
		{"a/confignil", map[string]any{"suppress-nil-assertion": true}},
		{"a/configerr", map[string]any{"suppress-err-assertion": true}},
		{"a/configcompare", map[string]any{"suppress-compare-assertion": true}},
		{"a/havelen0config", map[string]any{"allow-havelen-zero": true}},
		{"a/asyncconfig", map[string]any{"suppress-async-assertion": true}},
		{"a/focusconfig", map[string]any{"forbid-focus-container": true}},
		{"a/comparetypesconfig", map[string]any{"suppress-type-compare-assertion": true}},
		{"a/forceExpectTo", map[string]any{"force-expect-to": true}},
		{"a/timing", map[string]any{"validate-async-intervals": true}},
		{"a/vars-in-containers", map[string]any{"forbid-spec-pollution": true}},
		{"a/containers-vas-and-focus", map[string]any{"forbid-spec-pollution": true, "forbid-focus-container": true}},
		{"a/confighaveoccurred", map[string]any{"force-succeed": true}},
		{"a/assertiondescription", map[string]any{"force-assertion-description": true}},
		{"a/to_and_not", map[string]any{"force-tonot": true}},
	} {
		t.Run(c.pkg+"/flags", func(t *testing.T) {
			compared.Add(int64(compare(t, c.m, c.pkg)))
		})
	}
	t.Cleanup(func() {
		if compared.Load() == 0 {
			t.Error("hosted analyzer reported nothing on the upstream fixtures")
		}
	})
}

type capture struct {
	*testing.T
}

func (c *capture) Errorf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if strings.HasPrefix(msg, "loading ") {
		c.T.Errorf("%s", msg)
	}
}

func TestB1FixtureMatchesHosted(t *testing.T) {
	fixtures, err := filepath.Abs("../../../host/testdata")
	if err != nil {
		t.Fatal(err)
	}
	requireSameFindings(t, native(typedapi.GinkgolinterSettings{}), hosted(t, nil), fixtures, "ginkgolinterb1")
}
