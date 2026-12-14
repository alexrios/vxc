// Package gomodguardv2 is the gomodguard_v2 linter of github.com/ryancurrah/gomodguard/v2 v2.1.3, owned by vxc: it
// reports the imports of modules that the go.mod requirements block, with golangci-lint's settings and wording.
package gomodguardv2

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is gomodguard_v2 with golangci-lint's default settings, which block nothing.
var Analyzer = mustNew(typedapi.GomodguardV2Settings{})

func mustNew(s typedapi.GomodguardV2Settings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// Configure builds the analyzer from a linters.settings.gomodguard_v2 entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeLoose[typedapi.GomodguardV2Settings]("gomodguard_v2", m)
	if err != nil {
		return nil, err
	}
	a, err := New(s)
	if err != nil {
		return nil, fmt.Errorf("gomodguard_v2 settings: %w", err)
	}
	return a, nil
}

// New builds the analyzer from the settings, or returns the error for a version constraint that does not parse.
func New(s typedapi.GomodguardV2Settings) (*analysis.Analyzer, error) {
	cfg := config{localReplace: s.LocalReplaceDirectives}
	for _, r := range s.Allowed {
		m := allowedModule{module: r.Module, matchType: matchType(r.MatchType)}
		if err := constraint(r.Version, &m.version); err != nil {
			return nil, err
		}
		cfg.allowed = append(cfg.allowed, m)
	}
	for _, r := range s.Blocked {
		m := blockedModule{module: r.Module, matchType: matchType(r.MatchType), recommendations: r.Recommendations, reason: r.Reason}
		if err := constraint(r.Version, &m.version); err != nil {
			return nil, err
		}
		cfg.blocked = append(cfg.blocked, m)
	}
	idle := len(cfg.allowed)+len(cfg.blocked) == 0 && !cfg.localReplace
	if cfg.initMatchers() != nil {
		idle = true
	}
	var memo sync.Map
	return &analysis.Analyzer{
		Name:       "gomodguard_v2",
		Doc:        "reports imports of modules golangci-lint's gomodguard_v2 blocks",
		ResultType: reflect.TypeFor[struct{}](),
		Run: func(pass *analysis.Pass) (any, error) {
			if idle || len(pass.Files) == 0 {
				return struct{}{}, nil
			}
			blocked, err := blockedFor(pass, &cfg, &memo)
			if err != nil || blocked == nil {
				return struct{}{}, err
			}
			for _, file := range pass.Files {
				for _, spec := range file.Imports {
					for _, reason := range blocked.reasons(strings.TrimSpace(strings.Trim(spec.Path.Value, "\""))) {
						pass.Report(analysis.Diagnostic{Pos: spec.Pos(), Message: reason})
					}
				}
			}
			return struct{}{}, nil
		},
	}, nil
}

func constraint[C any](version string, into **C) error {
	if version == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(strconv.Quote(version)), into); err != nil {
		return fmt.Errorf("invalid constraint: %w", err)
	}
	return nil
}

type memoized struct {
	src     []byte
	blocked *blockedSet
}

func blockedFor(pass *analysis.Pass, cfg *config, memo *sync.Map) (*blockedSet, error) {
	name, src, f, err := goMod(pass)
	if f == nil || err != nil {
		return nil, err
	}
	if prev, ok := memo.Load(name); ok && bytes.Equal(prev.(memoized).src, src) {
		return prev.(memoized).blocked, nil
	}
	blocked := cfg.block(f)
	if !(cfg.localReplace && slices.ContainsFunc(f.Replace, func(r *modfile.Replace) bool { return r.New.Path != "" && r.New.Version == "" })) {
		memo.Store(name, memoized{src: src, blocked: blocked})
	}
	return blocked, nil
}

func goMod(pass *analysis.Pass) (string, []byte, *modfile.File, error) {
	tried := map[string]bool{}
	for _, file := range pass.Files {
		for dir := filepath.Dir(pass.Fset.File(file.FileStart).Name()); !tried[dir]; dir = filepath.Dir(dir) {
			tried[dir] = true
			name := filepath.Join(dir, "go.mod")
			src, err := os.ReadFile(filepath.Clean(name))
			if err != nil {
				continue
			}
			f, err := modfile.Parse("go.mod", src, nil)
			if err != nil {
				return "", nil, nil, fmt.Errorf("parse %s: %w", name, err)
			}
			for _, r := range f.Replace {
				if r.New.Version == "" && r.New.Path != "" && !filepath.IsAbs(r.New.Path) {
					r.New.Path = filepath.Join(dir, r.New.Path)
				}
			}
			return name, src, f, nil
		}
	}
	return "", nil, nil, nil
}
