// Package ireturn is vxc's port of the ireturn linter: it reports functions that return an interface.
package ireturn

import (
	"flag"
	"go/ast"
	gotypes "go/types"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/ireturn/internal/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ireturn/internal/types"
)

const name string = "ireturn"

type analyzer struct {
	once           sync.Once
	handler        config.Validator
	err            error
	disabledNolint bool
}

func (a *analyzer) run(pass *analysis.Pass) (interface{}, error) {

	a.once.Do(func() { a.readConfiguration(&pass.Analyzer.Flags) })

	if a.err != nil {
		return nil, a.err
	}

	ins, _ := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	dotImportedStd := make(map[string]struct{})
	ins.Preorder([]ast.Node{(*ast.ImportSpec)(nil)}, func(node ast.Node) {
		i, _ := node.(*ast.ImportSpec)
		if i.Name != nil && i.Name.Name == "." {
			dotImportedStd[strings.Trim(i.Path.Value, `"`)] = struct{}{}
		}
	})

	ins.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(node ast.Node) {

		f, _ := node.(*ast.FuncDecl)

		if f.Type == nil || f.Type.Results == nil {
			return
		}

		if !a.disabledNolint && hasDisallowDirective(f.Doc) {
			return
		}

		seen := make(map[string]bool, 4)

		for _, issue := range filterInterfaces(pass, f.Type, dotImportedStd) {
			if a.handler.IsValid(issue) {
				continue
			}

			issue.Enrich(f)

			key := issue.HashString()

			if ok := seen[key]; ok {
				continue
			}
			seen[key] = true

			pass.Report(issue.ExportDiagnostic())
		}
	})

	return nil, nil
}

func (a *analyzer) readConfiguration(fs *flag.FlagSet) {
	cnf, err := config.New(fs)
	if err != nil {
		a.err = err
		return
	}

	val := fs.Lookup("nonolint")
	if val != nil {
		a.disabledNolint = fs.Lookup("nonolint").Value.String() == "true"
	}

	a.handler = cnf
}

// NewAnalyzer returns the ireturn analyzer with the default allow list.
func NewAnalyzer() *analysis.Analyzer {
	a := analyzer{}

	return &analysis.Analyzer{
		Name:     name,
		Doc:      "Accept Interfaces, Return Concrete Types",
		Run:      a.run,
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Flags:    flags(),
	}
}

func flags() flag.FlagSet {
	set := flag.NewFlagSet("", flag.PanicOnError)
	set.String("allow", "", "accept-list of the comma-separated interfaces")
	set.String("reject", "", "reject-list of the comma-separated interfaces")
	set.Bool("nonolint", false, "disable nolint checks")
	return *set
}

func filterInterfaces(p *analysis.Pass, ft *ast.FuncType, di map[string]struct{}) []types.IFace {
	var results []types.IFace

	if ft.Results == nil {
		return results
	}

	for _, el := range ft.Results.List {
		switch v := el.Type.(type) {

		case *ast.InterfaceType:
			if len(v.Methods.List) == 0 {
				results = append(results, types.NewIssue("interface{}", types.EmptyInterface))
				continue
			}

			results = append(results, types.NewIssue("anonymous interface", types.AnonInterface))

		case *ast.Ident:

			t1 := p.TypesInfo.TypeOf(el.Type)
			val, ok := t1.Underlying().(*gotypes.Interface)
			if !ok {
				continue
			}

			var (
				name    = t1.String()
				isNamed = strings.Contains(name, ".")
				isEmpty = val.Empty()
			)

			if isEmpty && name == "any" {
				results = append(results, types.NewIssue(name, types.EmptyInterface))
				continue
			}

			if name == "error" {
				results = append(results, types.NewIssue(name, types.ErrorInterface))
				continue
			}

			if !isNamed {

				typeParams := val.String()
				prefix, suffix := "interface{", "}"
				typeParams = strings.TrimPrefix(typeParams, prefix)
				if strings.HasSuffix(typeParams, suffix) {
					typeParams = typeParams[:len(typeParams)-1]
				}

				goVersion := runtime.Version()
				if strings.HasPrefix(goVersion, "go1.18") || strings.HasPrefix(goVersion, "go1.19") {
					typeParams = strings.ReplaceAll(typeParams, "|", " | ")
				}

				results = append(results, types.IFace{
					Name:   name,
					Type:   types.Generic,
					OfType: typeParams,
				})
				continue
			}

			if len(di) > 0 {
				pkgName := stdPkgInterface(name)
				if _, ok := di[pkgName]; ok {
					results = append(results, types.NewIssue(name, types.NamedStdInterface))

					continue
				}
			}

			results = append(results, types.NewIssue(name, types.NamedInterface))

		case *ast.SelectorExpr:

			t1 := p.TypesInfo.TypeOf(el.Type)
			if !gotypes.IsInterface(t1.Underlying()) {
				continue
			}

			word := t1.String()
			if isStdPkgInterface(word) {
				results = append(results, types.NewIssue(word, types.NamedStdInterface))
				continue
			}

			results = append(results, types.NewIssue(word, types.NamedInterface))
		}
	}

	return results
}

func stdPkgInterface(named string) string {

	idx := strings.LastIndex(named, ".")
	if idx == -1 {
		return ""
	}

	return stdPkg(named[0:idx])
}

func isStdPkgInterface(namedInterface string) bool {
	return stdPkgInterface(namedInterface) != ""
}

func stdPkg(pkg string) string {
	if _, ok := std[pkg]; ok {
		return pkg
	}

	return ""
}
