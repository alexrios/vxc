// Package revive runs the revive rules with golangci-lint settings and wording.
package revive

import (
	"bufio"
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/packagepath"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/position"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const linterName = "revive"

const doc = "runs revive's rules, with golangci-lint's revive settings and wording"

// Analyzer is the default revive analyzer.
var Analyzer = &analysis.Analyzer{
	Name: linterName,
	Doc:  doc,
	Run: func(pass *analysis.Pass) (any, error) {
		a, err := defaultAnalyzer()
		if err != nil {
			return nil, err
		}
		return a.Run(pass)
	},
}

var defaultAnalyzer = sync.OnceValues(func() (*analysis.Analyzer, error) {
	return Configure(nil)
})

// Configure builds the analyzer for the linter settings m.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	return ConfigureAt(m, "")
}

// ConfigureAt builds the native revive analyzer from its settings, naming files relative to workdir as golangci-lint does from its working directory.
func ConfigureAt(m map[string]any, workdir string) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ReviveSettings](linterName, m)
	if err != nil {
		return nil, err
	}
	r, err := setup(s, workdir)
	if err != nil {
		return nil, fmt.Errorf("revive settings: %w", err)
	}
	return &analysis.Analyzer{Name: linterName, Doc: doc, Run: r.run}, nil
}

type run struct {
	target  string
	workdir string
	entries []lint.Entry
	config  lint.Config
}

func (r *run) run(pass *analysis.Pass) (any, error) {
	units := position.Units(pass, r.workdir)
	if len(units) == 0 {
		return nil, nil
	}
	cwd := r.workdir
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	pkg := lint.NewPackage(pass.Fset, stdImports(pass), r.goVersion(pass))
	files := make([]*lint.File, 0, len(units))
	for _, u := range units {
		content, err := pass.ReadFile(u.Name)
		if err != nil {
			return nil, fmt.Errorf("error during linting: %w", err)
		}
		if isGenerated(content) {
			continue
		}
		shown := relativeName(cwd, u.Name)
		syntax := u.AST
		if u.Redirected() {
			syntax, err = parser.ParseFile(pkg.Fset, shown, content, parser.ParseComments)
			if err != nil {
				continue
			}
		}
		f := lint.NewFile(shown, content, syntax, pkg)
		pkg.Files()[shown] = f
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, nil
	}
	pkg.ScanSortable()
	for _, f := range files {
		for _, failure := range f.Lint(r.entries, r.config) {
			if (pass.TypesInfo == nil || pass.Pkg == nil) && needsTypes(failure.RuleName) {
				continue
			}
			position.Report(pass, units, failure.Position.Start, failure.Position.End, failure.RuleName, failure.Failure, failure.ReplacementLine)
		}
	}
	return nil, nil
}

func relativeName(cwd, name string) string {
	if cwd == "" {
		return name
	}
	if rel, err := filepath.Rel(cwd, name); err == nil {
		return rel
	}
	return name
}

func stdImports(pass *analysis.Pass) map[string]*types.Package {
	std := map[string]*types.Package{"unsafe": types.Unsafe}
	if pass.Pkg == nil {
		return std
	}
	for _, imp := range pass.Pkg.Imports() {
		path := imp.Path()
		if !packagepath.MaybeStdPackage(path) {
			continue
		}
		if m := pass.Module; m != nil && m.Path != "" && (path == m.Path || strings.HasPrefix(path, m.Path+"/")) {
			continue
		}
		if pass.Pkg.Path() == path+"_test" {
			imp = withoutTestExports(pass.Fset, imp)
		}
		std[path] = imp
		if alias, ok := strings.CutPrefix(path, "vendor/"); ok {
			std[alias] = imp
		}
	}
	return std
}

func withoutTestExports(fset *token.FileSet, pkg *types.Package) *types.Package {
	regular := types.NewPackage(pkg.Path(), pkg.Name())
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if obj.Exported() && !strings.HasSuffix(fset.PositionFor(obj.Pos(), false).Filename, "_test.go") {
			regular.Scope().Insert(obj)
		}
	}
	regular.MarkComplete()
	return regular
}

func (r *run) goVersion(pass *analysis.Pass) string {
	if r.target != "" {
		return r.target
	}
	if pass.Pkg != nil {
		if v := pass.Pkg.GoVersion(); v != "" {
			return strings.TrimPrefix(v, "go")
		}
	}
	if pass.Module != nil && pass.Module.GoVersion != "" {
		return pass.Module.GoVersion
	}
	return "1.0"
}

var (
	generatedPrefix = []byte("// Code generated ")
	generatedSuffix = []byte(" DO NOT EDIT.")
)

func isGenerated(src []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		b := sc.Bytes()
		if bytes.HasPrefix(b, generatedPrefix) && bytes.HasSuffix(b, generatedSuffix) && len(b) >= len(generatedPrefix)+len(generatedSuffix) {
			return true
		}
	}
	return false
}
