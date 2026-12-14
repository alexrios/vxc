// Package linter is part of the ginkgolinter translation.
package linter

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/config"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/formatter"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/ginkgohandler"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegahandler"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/reports"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/rules"
)

// GinkgoLinter applies the ginkgolinter rules to the files of a pass.
type GinkgoLinter struct {
	config *config.Config
}

// NewGinkgoLinter returns a linter that applies the rules selected by the config.
func NewGinkgoLinter(config *config.Config) *GinkgoLinter {
	return &GinkgoLinter{
		config: config,
	}
}

// Run reports the ginkgo and gomega misuses of the package under analysis.
func (l *GinkgoLinter) Run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		fileConfig := l.config.Clone()

		cm := ast.NewCommentMap(pass.Fset, file, file.Comments)

		fileConfig.UpdateFromFile(cm)

		gomegaHndlr := gomegahandler.GetGomegaHandler(file, pass)
		ginkgoHndlr := ginkgohandler.GetGinkgoHandler(file)

		if gomegaHndlr == nil && ginkgoHndlr == nil {

			continue
		}

		ast.Inspect(file, func(n ast.Node) bool {
			if ginkgoHndlr != nil {
				goDeeper := false
				spec, ok := n.(*ast.ValueSpec)
				if ok {
					for _, val := range spec.Values {
						goDeeper = ginkgoHndlr.HandleGinkgoSpecs(val, fileConfig, pass) || goDeeper
					}
				}
				if goDeeper {
					return true
				}
			}

			stmt, ok := n.(*ast.ExprStmt)
			if !ok {
				return true
			}

			assertionExp, ok := stmt.X.(*ast.CallExpr)
			if !ok {
				return true
			}

			config := fileConfig.Clone()
			if comments, ok := cm[stmt]; ok {
				config.UpdateFromComment(comments)
			}

			if ginkgoHndlr != nil {
				if ginkgoHndlr.HandleGinkgoSpecs(assertionExp, config, pass) {
					return true
				}
			}

			if gomegaHndlr == nil {
				return true
			}

			gexp := expression.New(assertionExp, pass, gomegaHndlr, getTimePkg(file))
			if gexp == nil {
				return true
			}

			reportBuilder := reports.NewBuilder(assertionExp, formatter.NewGoFmtFormatter(pass.Fset))
			return checkGomegaExpression(gexp, config, reportBuilder, pass)
		})
	}
	return nil, nil
}

func checkGomegaExpression(gexp *expression.GomegaExpression, config config.Config, reportBuilder *reports.Builder, pass *analysis.Pass) bool {
	goNested := false
	if rules.GetMissingAssertionRule().Apply(gexp, config, reportBuilder) {
		goNested = true
	} else if gexp.IsAsync() {
		rules.GetAsyncRules().Apply(gexp, config, reportBuilder)
		goNested = true
	} else {
		rules.GetRules().Apply(gexp, config, reportBuilder)
	}

	if reportBuilder.HasReport() {
		reportBuilder.SetFixOffer(gexp.GetClone())
		pass.Report(reportBuilder.Build())
	}

	return goNested
}

func getTimePkg(file *ast.File) string {
	timePkg := "time"
	for _, imp := range file.Imports {
		if imp.Path.Value == `"time"` && imp.Name != nil {
			timePkg = imp.Name.Name
		}
	}

	return timePkg
}
