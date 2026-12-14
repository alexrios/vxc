// Package gocritic hosts go-critic with settings compatible with golangci-lint.
package gocritic

import (
	"go/token"
	"go/version"
	"io"
	"path/filepath"
	"reflect"
	"sync"

	"github.com/go-critic/go-critic/checkers"
	"github.com/go-critic/go-critic/linter"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host/internal/shared"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic/settings"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

var gocriticParamsMu sync.RWMutex

var gocriticEmbedded = sync.OnceValue(checkers.InitEmbeddedRules)

type gocriticPrepared struct {
	infos  []*linter.CheckerInfo
	params []settings.Override
}

func gocriticPrepare(s typedapi.GocriticSettings, warn io.Writer) (*gocriticPrepared, error) {
	if err := gocriticEmbedded(); err != nil {
		return nil, err
	}
	gocriticParamsMu.RLock()
	defer gocriticParamsMu.RUnlock()
	infos, err := settings.Select(s, linter.GetCheckersInfo(), warn)
	if err != nil {
		return nil, err
	}
	params, err := settings.Params(s, infos, warn)
	if err != nil {
		return nil, err
	}
	return &gocriticPrepared{infos: infos, params: params}, nil
}

// Warning is one go-critic finding: its position, its text and the optional edit that go-critic suggests for it.
type Warning struct {
	Pos  token.Pos
	Text string
	Fix  *analysis.TextEdit
}

// Linter builds the hosted gocritic from its golangci-lint settings. Default settings are prepared on first use, so loading the embedded ruleguard checkers costs nothing at start-up.
func Linter(s typedapi.GocriticSettings) (*analysis.Analyzer, error) {
	prepare := sync.OnceValues(func() (*gocriticPrepared, error) {
		return gocriticPrepare(s, shared.Warnings)
	})
	if !reflect.ValueOf(s).IsZero() {
		if _, err := prepare(); err != nil {
			return nil, err
		}
	}
	return &analysis.Analyzer{
		Name:       "gocritic",
		Doc:        "runs go-critic checkers with compatible gocritic settings",
		ResultType: reflect.TypeFor[struct{}](),
		Run: func(pass *analysis.Pass) (any, error) {
			p, err := prepare()
			if err != nil {
				return nil, err
			}
			ctx := linter.NewContext(pass.Fset, pass.TypesSizes)
			if v, err := linter.ParseGoVersion(version.Lang(pass.Pkg.GoVersion())); err == nil {
				ctx.GoVersion = v
			}
			ctx.SetPackageInfo(pass.TypesInfo, pass.Pkg)
			checkers, err := gocriticCheckers(ctx, p.infos, p.params)
			if err != nil {
				return nil, err
			}
			for _, f := range pass.Files {
				ctx.SetFileInfo(filepath.Base(pass.Fset.Position(f.Pos()).Filename), f)
				for i, checker := range checkers {
					for _, w := range checker.Check(f) {
						pass.Report(diagnostic(p.infos[i].Name, Warning{Pos: w.Pos, Text: w.Text, Fix: quickFix(w)}))
					}
				}
			}
			return struct{}{}, nil
		},
	}, nil
}

func quickFix(w linter.Warning) *analysis.TextEdit {
	if !w.HasQuickFix() {
		return nil
	}
	return &analysis.TextEdit{Pos: w.Suggestion.From, End: w.Suggestion.To, NewText: w.Suggestion.Replacement}
}

func diagnostic(name string, w Warning) analysis.Diagnostic {
	d := analysis.Diagnostic{Pos: w.Pos, Message: name + ": " + w.Text}
	if w.Fix != nil {
		d.SuggestedFixes = []analysis.SuggestedFix{{TextEdits: []analysis.TextEdit{*w.Fix}}}
	}
	return d
}

func gocriticCheckers(ctx *linter.Context, infos []*linter.CheckerInfo, params []settings.Override) ([]*linter.Checker, error) {
	if len(params) == 0 {
		gocriticParamsMu.RLock()
		defer gocriticParamsMu.RUnlock()
		return gocriticBuild(ctx, infos)
	}
	gocriticParamsMu.Lock()
	defer gocriticParamsMu.Unlock()
	saved := make([]any, len(params))
	for i, p := range params {
		saved[i] = p.Param.Value
		p.Param.Value = p.Value
	}
	defer func() {
		for i := len(params) - 1; i >= 0; i-- {
			params[i].Param.Value = saved[i]
		}
	}()
	return gocriticBuild(ctx, infos)
}

// CheckerError identifies a checker that failed to initialize.
type CheckerError struct {
	Name string
	Err  error
}

// Error names the checker and its initialisation failure.
func (e *CheckerError) Error() string { return "gocritic: " + e.Name + ": " + e.Err.Error() }

// Unwrap returns the initialisation failure.
func (e *CheckerError) Unwrap() error { return e.Err }

func gocriticBuild(ctx *linter.Context, infos []*linter.CheckerInfo) ([]*linter.Checker, error) {
	out := make([]*linter.Checker, 0, len(infos))
	for _, info := range infos {
		c, err := linter.NewChecker(ctx, info)
		if err != nil {
			return nil, &CheckerError{Name: info.Name, Err: err}
		}
		out = append(out, c)
	}
	return out, nil
}
