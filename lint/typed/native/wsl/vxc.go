package wsl

import (
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is wsl with golangci-lint's default settings, built on its first run.
var Analyzer = &analysis.Analyzer{
	Name:             "wsl",
	Doc:              "add or remove empty lines",
	Run:              runDefault,
	RunDespiteErrors: true,
}

var (
	defaultOnce sync.Once
	defaultA    *analysis.Analyzer
)

func runDefault(pass *analysis.Pass) (any, error) {
	defaultOnce.Do(func() { defaultA = wslLinter(typedapi.WslSettings{}) })
	return defaultA.Run(pass)
}

// Configure builds the analyzer from a linters.settings.wsl entry, as the hosted one reads it.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.WslSettings]("wsl", m)
	if err != nil {
		return nil, err
	}
	return wslLinter(s), nil
}

func overlay(user typedapi.LooseStrings, def ...string) []string {
	for i, u := range user {
		if i < len(def) {
			def[i] = u
		} else {
			def = append(def, u)
		}
	}
	return def
}

func wslLinter(s typedapi.WslSettings) *analysis.Analyzer {
	c := &Configuration{
		AllowAssignAndAnythingCuddle:     bool(s.AllowAssignAndAnything),
		AllowAssignAndCallCuddle:         s.AllowAssignAndCall.Or(true),
		AllowCuddleDeclaration:           bool(s.AllowCuddleDeclarations),
		AllowMultiLineAssignCuddle:       s.AllowMultilineAssign.Or(true),
		AllowSeparatedLeadingComment:     bool(s.AllowSeparatedLeadingComment),
		AllowTrailingComment:             bool(s.AllowTrailingComment),
		ForceCuddleErrCheckAndAssign:     bool(s.ForceErrCuddling),
		ForceExclusiveShortDeclarations:  bool(s.ForceShortDeclCuddling),
		StrictAppend:                     s.StrictAppend.Or(true),
		IncludeGenerated:                 true,
		AllowCuddleWithCalls:             overlay(s.AllowCuddleWithCalls, "Lock", "RLock"),
		AllowCuddleWithRHS:               overlay(s.AllowCuddleWithRHS, "Unlock", "RUnlock"),
		ErrorVariableNames:               overlay(s.ErrorVariableNames, "err"),
		ForceCaseTrailingWhitespaceLimit: int(s.ForceCaseTrailingWhitespace),
		AllowCuddleUsedInBlock:           bool(s.AllowCuddleUsedInBlock),
	}
	return NewAnalyzer(c)
}
