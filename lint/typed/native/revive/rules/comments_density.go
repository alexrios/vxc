package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// CommentsDensityRule enforces a minimum proportion of comments per file.
type CommentsDensityRule struct {
	minimumCommentsDensity int64
}

const defaultMinimumCommentsPercentage = 0

var _ lint.ConfigurableRule = (*CommentsDensityRule)(nil)

// Configure sets the minimum comment percentage.
func (r *CommentsDensityRule) Configure(arguments lint.Arguments) error {
	if len(arguments) < 1 {
		r.minimumCommentsDensity = defaultMinimumCommentsPercentage
		return nil
	}

	var ok bool
	r.minimumCommentsDensity, ok = arguments[0].(int64)
	if !ok {
		return fmt.Errorf("invalid argument for %q rule: argument should be an int, got %T", r.Name(), arguments[0])
	}
	return nil
}

// Apply reports files with too few comment lines relative to the statement count.
func (r *CommentsDensityRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns a statement counter and density check when the minimum is positive.
func (r *CommentsDensityRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if r.minimumCommentsDensity <= 0 {
		return nil, nil
	}
	statementsCount := 0
	return &inspectVisitor{visit: func(n ast.Node) {
		switch n.(type) {
		case *ast.ExprStmt, *ast.AssignStmt, *ast.ReturnStmt, *ast.GoStmt, *ast.DeferStmt,
			*ast.BranchStmt, *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt,
			*ast.SelectStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause,
			*ast.DeclStmt, *ast.FuncDecl:
			statementsCount++
		}
	}}, func() []lint.Failure {
		commentsLines := countDocLines(file.AST.Comments)

		density := (float32(commentsLines) / float32(statementsCount+commentsLines)) * 100

		if density < float32(r.minimumCommentsDensity) {
			return []lint.Failure{
				{
					Category:   lint.FailureCategoryMaintenance,
					Node:       file.AST,
					Confidence: 1,
					Failure: fmt.Sprintf("the file has a comment density of %2.f%% (%d comment lines for %d code lines) but expected a minimum of %d%%",
						density, commentsLines, statementsCount, r.minimumCommentsDensity),
				},
			}
		}

		return nil
	}
}

// Name returns the revive rule name "comments-density".
func (*CommentsDensityRule) Name() string {
	return "comments-density"
}

func countDocLines(comments []*ast.CommentGroup) int {
	acc := 0
	for _, c := range comments {
		lines := strings.Split(c.Text(), "\n")
		acc += len(lines) - 1
	}

	return acc
}
