// Package embeddedstructfieldcheck is the embeddedstructfieldcheck analyzer of github.com/manuelarte/embeddedstructfieldcheck
// v0.4.0, owned by vxc: embedded fields come first, then an empty line, and sync mutexes are not embedded when asked.
package embeddedstructfieldcheck

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is embeddedstructfieldcheck with golangci-lint's default settings.
var Analyzer = New(typedapi.EmbeddedstructfieldcheckSettings{})

// New returns the analyzer for the settings; a nil empty-line setting keeps the empty-line check on.
func New(s typedapi.EmbeddedstructfieldcheckSettings) *analysis.Analyzer {
	emptyLine := s.EmptyLine == nil || *s.EmptyLine
	forbidMutex := s.ForbidMutex
	return &analysis.Analyzer{
		Name:     "embeddedstructfieldcheck",
		Doc:      "Embedded types should be at the top of the field list of a struct, and there must be an empty line separating embedded fields from regular fields.",
		URL:      "https://github.com/manuelarte/embeddedstructfieldcheck",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			if !ok {
				return nil, nil
			}
			insp.Preorder([]ast.Node{(*ast.StructType)(nil)}, func(n ast.Node) {
				if st, ok := n.(*ast.StructType); ok {
					checkStruct(pass, st, emptyLine, forbidMutex)
				}
			})
			return nil, nil
		},
	}
}

// Configure builds the analyzer from the linters.settings.embeddedstructfieldcheck entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.EmbeddedstructfieldcheckSettings]("embeddedstructfieldcheck", m)
	if err != nil {
		return nil, fmt.Errorf("embeddedstructfieldcheck settings: %w", err)
	}
	return New(s), nil
}

func checkStruct(pass *analysis.Pass, st *ast.StructType, emptyLine, forbidMutex bool) {
	var lastEmbedded, firstRegular *ast.Field
	for _, field := range st.Fields.List {
		if len(field.Names) != 0 {
			if firstRegular == nil {
				firstRegular = field
			}
			continue
		}
		if forbidMutex {
			reportMutex(pass, field)
		}
		if lastEmbedded == nil || lastEmbedded.Pos() < field.Pos() {
			lastEmbedded = field
		}
		if firstRegular != nil && firstRegular.Pos() < field.Pos() {
			pass.Report(analysis.Diagnostic{
				Pos:     field.Pos(),
				Message: "embedded fields should be listed before regular fields",
			})
			return
		}
	}
	if emptyLine {
		checkMissingSpace(pass, lastEmbedded, firstRegular)
	}
}

func reportMutex(pass *analysis.Pass, field *ast.Field) {
	switch e := field.Type.(type) {
	case *ast.StarExpr:
		if se, ok := e.X.(*ast.SelectorExpr); ok {
			reportSyncMutex(pass, se)
		}
	case *ast.SelectorExpr:
		reportSyncMutex(pass, e)
	}
}

func reportSyncMutex(pass *analysis.Pass, se *ast.SelectorExpr) {
	pkg, ok := se.X.(*ast.Ident)
	if !ok {
		return
	}
	if pkg.Name == "sync" && (se.Sel.Name == "Mutex" || se.Sel.Name == "RWMutex") {
		pass.Report(analysis.Diagnostic{
			Pos:     se.Pos(),
			Message: fmt.Sprintf("%s.%s should not be embedded", se.X, se.Sel.Name),
		})
	}
}

func checkMissingSpace(pass *analysis.Pass, lastEmbedded, firstRegular *ast.Field) {
	if lastEmbedded == nil || firstRegular == nil {
		return
	}
	line := pass.Fset.Position(lastEmbedded.End()).Line
	start := firstRegular.Pos()
	if firstRegular.Doc != nil {
		start = firstRegular.Doc.Pos()
	}
	if pass.Fset.Position(start).Line == line+2 {
		return
	}
	pass.Report(analysis.Diagnostic{
		Pos:     lastEmbedded.Pos(),
		Message: "there must be an empty line separating embedded fields from regular fields",
		SuggestedFixes: []analysis.SuggestedFix{{
			Message:   "adding extra line separating embedded fields from regular fields",
			TextEdits: []analysis.TextEdit{{Pos: start, NewText: []byte("\n\n")}},
		}},
	})
}
