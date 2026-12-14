// Package gomodguard is the gomodguard linter of github.com/ryancurrah/gomodguard v1.4.1, owned by vxc: an import of a
// module that the go.mod of the package does not allow, blocks or pins to a version, or a local replace directive.
package gomodguard

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is the gomodguard analyzer with the default settings.
var Analyzer = New(typedapi.GomodguardSettings{})

// New returns the analyzer for the given settings, as the hosted gomodguard builds it: with no allowed, blocked or
// local replace rule it reports nothing.
func New(s typedapi.GomodguardSettings) *analysis.Analyzer {
	cfg := &configuration{
		allowed:                allowed{modules: s.Allowed.Modules, domains: s.Allowed.Domains},
		localReplaceDirectives: s.Blocked.LocalReplaceDirectives,
	}
	for _, m := range s.Blocked.Modules {
		rule := map[string]blockedModule{}
		for k, v := range m {
			rule[k] = blockedModule{recommendations: v.Recommendations, reason: v.Reason}
		}
		cfg.blockedModules = append(cfg.blockedModules, rule)
	}
	for _, m := range s.Blocked.Versions {
		rule := map[string]blockedVersion{}
		for k, v := range m {
			rule[k] = blockedVersion{version: v.Version, reason: v.Reason}
		}
		cfg.blockedVersions = append(cfg.blockedVersions, rule)
	}
	idle := len(cfg.allowed.modules)+len(cfg.allowed.domains)+len(cfg.blockedModules)+len(cfg.blockedVersions) == 0 && !cfg.localReplaceDirectives
	return guardAnalyzer("gomodguard", idle, func(f *modfile.File) func(string) []issue {
		p := &processor{config: cfg, modfile: f}
		p.setBlockedModules()
		return func(name string) []issue { return p.processFiles([]string{name}) }
	})
}

// Configure builds the analyzer from a linters.settings.gomodguard entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeLoose[typedapi.GomodguardSettings]("gomodguard", m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

func guardAnalyzer(name string, idle bool, build func(*modfile.File) func(string) []issue) *analysis.Analyzer {
	return modAnalyzer(name, "reports imports of modules golangci-lint's "+name+" blocks", func(pass *analysis.Pass) error {
		if idle || len(pass.Files) == 0 {
			return nil
		}
		_, _, f, err := goMod(pass)
		if f == nil || err != nil {
			return err
		}
		process := build(f)
		for _, file := range pass.Files {
			tf := pass.Fset.File(file.FileStart)
			for _, i := range process(tf.Name()) {
				pos := file.FileStart
				if i.position.Filename != "" {
					pos = tf.Pos(i.position.Offset)
				}
				pass.Report(analysis.Diagnostic{Pos: pos, Message: i.reason})
			}
		}
		return nil
	})
}

func modAnalyzer(name, doc string, run func(*analysis.Pass) error) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:       name,
		Doc:        doc,
		ResultType: reflect.TypeFor[struct{}](),
		Run: func(pass *analysis.Pass) (any, error) {
			return struct{}{}, run(pass)
		},
	}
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
			absolute(f, dir)
			return name, src, f, nil
		}
	}
	return "", nil, nil, nil
}

func absolute(f *modfile.File, dir string) {
	for _, r := range f.Replace {
		if r.New.Version == "" && r.New.Path != "" && !filepath.IsAbs(r.New.Path) {
			r.New.Path = filepath.Join(dir, r.New.Path)
		}
	}
}
