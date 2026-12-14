package native_test

import (
	"os"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native/errcheck"
)

// BenchmarkErrcheck runs only the analyzer, hosted and native, over the packages of the module under VX_BENCH_DIR (the
// repository's own lint module by default), already type-checked: the cost of the checker without the engine's.
func BenchmarkErrcheck(b *testing.B) {
	dir := os.Getenv("VX_BENCH_DIR")
	if dir == "" {
		dir = "../.."
	}
	cfg := &packages.Config{Dir: dir, Tests: true, Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes | packages.NeedImports | packages.NeedDeps}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		b.Fatal(err)
	}
	var roots []*packages.Package
	for _, p := range pkgs {
		if p.TypesInfo != nil && len(p.Errors) == 0 {
			roots = append(roots, p)
		}
	}
	for _, c := range []struct {
		name string
		a    *analysis.Analyzer
	}{{"hosted", oracletest.HostedAnalyzer("errcheck")}, {"native", errcheck.Analyzer}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			found := 0
			for range b.N {
				found = 0
				for _, p := range roots {
					pass := &analysis.Pass{
						Analyzer: c.a, Fset: p.Fset, Files: p.Syntax, Pkg: p.Types, TypesInfo: p.TypesInfo, TypesSizes: p.TypesSizes,
						ResultOf: map[*analysis.Analyzer]any{},
						Report:   func(analysis.Diagnostic) { found++ },
					}
					if _, err := c.a.Run(pass); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.ReportMetric(float64(found), "findings")
		})
	}
}
