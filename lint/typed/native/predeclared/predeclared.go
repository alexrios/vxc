// Package predeclared is the predeclared linter of github.com/nishanths/predeclared v0.3.0, owned by vxc: comments
// stripped, imports on vxc's copies.
package predeclared

import (
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var (
	fMode     = string(shadow)
	fIgnore   = ""
	fPkgLevel = false
	fField    = false
)

func resetFlags() {
	fMode = string(shadow)
	fIgnore = ""
	fPkgLevel = false
	fField = false
}

func setup() bool {
	Analyzer.Flags.StringVar(&fMode, "mode", fMode, "select the categories of issues to report, any subset of \"ds\"")
	Analyzer.Flags.StringVar(&fIgnore, "ignore", fIgnore, "ignore these predeclared identifiers, comma-separated list")
	Analyzer.Flags.BoolVar(&fPkgLevel, "pkglevel", fPkgLevel, "analyze package-level declarations and import declarations only")
	Analyzer.Flags.BoolVar(&fField, "q", fField, "analyze field names and method names")
	return true
}

// Analyzer reports what the hosted predeclared reports.
var Analyzer = &analysis.Analyzer{
	Name: "predeclared",
	Doc:  "find declarations that shadow Go's predeclared identifiers",
	Run:  run,
}

type mode rune

const (
	declare mode = 'd'
	shadow  mode = 's'
)

func run(pass *analysis.Pass) (any, error) {
	ignore := make(map[string]struct{})
	if fIgnore != "" {
		for name := range strings.SplitSeq(fIgnore, ",") {
			ignore[strings.TrimSpace(name)] = struct{}{}
		}
	}

	modes, err := parseMode(fMode)
	if err != nil {
		return nil, fmt.Errorf("invalid value for flag -mode: %w", err)
	}

	cfg := config{
		modes:        modes,
		pkgLevelOnly: fPkgLevel,
		checkFields:  fField,
		ignore:       ignore,
	}
	for _, file := range pass.Files {
		check(pass, &cfg, file)
	}
	return nil, nil
}

func parseMode(s string) ([]mode, error) {
	if s == "" {
		return nil, errors.New("empty string")
	}
	var ret []mode
	for _, v := range s {
		switch v := mode(v); v {
		case declare, shadow:
			if !slices.Contains(ret, v) {
				ret = append(ret, v)
			}
		default:
			return nil, fmt.Errorf("invalid letter %c", v)
		}
	}
	slices.Sort(ret)
	return ret, nil
}

func messagePrefix(m mode) string {
	switch m {
	case declare:
		return "same name as"
	case shadow:
		return "shadows"
	default:
		panic(fmt.Sprintf("internal error: unknown mode %v", m))
	}
}

type config struct {
	modes        []mode
	pkgLevelOnly bool
	checkFields  bool
	ignore       map[string]struct{}
}

func assert(v bool) {
	if !v {
		panic("assertion failed")
	}
}

func shadowsPredeclared(obj types.Object) bool {
	if !doc.IsPredeclared(obj.Name()) {
		panic("bad object name")
	}

	u := types.Universe.Lookup(obj.Name())
	assert(u != nil)

	c := lookupWhile(obj.Parent(), obj.Name(), obj.Pos(), func(obj2 types.Object) bool { return obj2 == obj })
	return c == u
}

func check(pass *analysis.Pass, cfg *config, file *ast.File) {

	reported := make(map[mode]map[token.Pos]struct{})
	for _, mode := range cfg.modes {
		reported[mode] = make(map[token.Pos]struct{})
	}

	reportAtMostOnce := func(mode mode, pos token.Pos, name string) {
		if _, ok := reported[mode][pos]; ok {
			return
		}
		pass.Reportf(pos, "%s: %s predeclared identifier", name, messagePrefix(mode))
		reported[mode][pos] = struct{}{}
	}

	for n := range ast.Preorder(file) {
		switch x := n.(type) {
		case *ast.Ident:

			if obj, ok := pass.TypesInfo.Defs[x]; ok && obj != nil {
				handleObject(obj, cfg, reportAtMostOnce)
			}
		case *ast.ImportSpec, *ast.CaseClause, *ast.Field:
			if obj, ok := pass.TypesInfo.Implicits[x]; ok && obj != nil {
				handleObject(obj, cfg, reportAtMostOnce)
			}
		}
	}
}

func handleObject(obj types.Object, cfg *config, report func(mode, token.Pos, string)) {
	if _, ok := cfg.ignore[obj.Name()]; ok {
		return
	}

	if !doc.IsPredeclared(obj.Name()) {
		return
	}

	if cfg.pkgLevelOnly {
		switch obj.(type) {
		case *types.PkgName:

			_ = obj
		default:

			if !isPkgLevel(obj) {
				return
			}
		}
	}

modeloop:
	for _, mode := range cfg.modes {
		switch mode {
		case declare:
			switch obj := obj.(type) {
			case *types.Var:
				if obj.IsField() && !cfg.checkFields {
					continue modeloop
				}
			case *types.Func:

				if obj.Parent() == nil && !cfg.checkFields {
					continue modeloop
				}
			}
		case shadow:
			switch obj := obj.(type) {
			case *types.Label:

				continue modeloop
			case *types.Var:
				if obj.IsField() {
					continue modeloop
				}
			case *types.Func:
				if obj.Parent() == nil {
					continue modeloop
				}
			}
			if !shadowsPredeclared(obj) {
				continue modeloop
			}
		}
		report(mode, obj.Pos(), obj.Name())
	}
}

func lookupWhile(s *types.Scope, name string, pos token.Pos, f func(types.Object) bool) types.Object {
	for {
		_, c := s.LookupParent(name, pos)
		if f(c) && s != nil {
			s = s.Parent()
			continue
		}
		return c
	}
}

func isPkgLevel(obj types.Object) bool {
	return obj.Pkg() != nil && obj.Pkg().Scope().Lookup(obj.Name()) == obj
}

var _ = setup()
