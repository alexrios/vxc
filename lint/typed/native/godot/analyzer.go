package godot

import (
	"fmt"
	"go/token"
	"regexp"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is godot with the default golangci-lint settings.
var Analyzer, _ = New(typedapi.GodotSettings{})

// New returns the analyzer for the settings, reporting each issue with the fix golangci-lint applies.
func New(s typedapi.GodotSettings) (*analysis.Analyzer, error) {
	settings := Settings{Scope: Scope(s.Scope), Exclude: s.Exclude, Period: true, Capital: s.Capital}
	if s.Period != nil {
		settings.Period = *s.Period
	}
	if settings.Scope == "" {
		settings.Scope = DeclScope
	}
	for _, e := range s.Exclude {
		if _, err := regexp.Compile(e); err != nil {
			return nil, fmt.Errorf("godot: %w", err)
		}
	}
	return &analysis.Analyzer{
		Name: "godot",
		Doc:  "Check if comments end in a period",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, file := range pass.Files {
				issues, err := Run(file, pass.Fset, settings)
				if err != nil {
					return nil, err
				}
				if len(issues) == 0 {
					continue
				}
				f := pass.Fset.File(file.Pos())
				for _, i := range issues {
					start, end := f.Pos(i.Pos.Offset), endOfLine(f, i.Pos.Line)
					pass.Report(analysis.Diagnostic{
						Pos:     start,
						End:     end,
						Message: i.Message,
						SuggestedFixes: []analysis.SuggestedFix{{
							TextEdits: []analysis.TextEdit{{Pos: start, End: end, NewText: []byte(i.Replacement)}},
						}},
					})
				}
			}
			return nil, nil
		},
	}, nil
}

// Configure builds the analyzer from a linters.settings.godot entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.GodotSettings]("godot", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

func endOfLine(f *token.File, line int) token.Pos {
	if line >= f.LineCount() {
		return f.Pos(f.Size())
	}
	return f.LineStart(line+1) - token.Pos(1)
}
