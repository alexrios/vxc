package gocritic

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-critic/go-critic/linter"
	"github.com/quasilyte/go-ruleguard/ruleguard"
	"golang.org/x/tools/go/analysis"
)

type parseErrorHandler struct {
	failureConditions map[string]func(err error) bool
}

func (e parseErrorHandler) failOnParseError(parseError error) bool {
	for _, p := range e.failureConditions {
		if p(parseError) {
			return true
		}
	}
	return false
}

func newErrorHandler(failOnErrorFlag string) (*parseErrorHandler, error) {
	h := parseErrorHandler{
		failureConditions: make(map[string]func(err error) bool),
	}
	failOnErrorPredicates := map[string]func(error) bool{
		"dsl":    func(err error) bool { var e *ruleguard.ImportError; return !errors.As(err, &e) },
		"import": func(err error) bool { var e *ruleguard.ImportError; return errors.As(err, &e) },
		"all":    func(_ error) bool { return true },
	}
	for _, k := range strings.Split(failOnErrorFlag, ",") {
		if k == "" {
			continue
		}
		if p, ok := failOnErrorPredicates[k]; ok {
			h.failureConditions[k] = p
		} else {
			supportedValues := []string{}
			for key := range failOnErrorPredicates {
				supportedValues = append(supportedValues, key)
			}
			return nil, fmt.Errorf("ruleguard init error: 'failOnError' flag '%s' is invalid. It must be a comma-separated list and supported values are '%s'",
				k, strings.Join(supportedValues, ","))
		}
	}
	return &h, nil
}

func newRuleguard(pass *analysis.Pass, params linter.CheckerParams, warn func(Warning), quiet bool) (fileWalker, error) {
	rulesFlag := params.String("rules")
	if rulesFlag == "" {
		return func(*ast.File) {}, nil
	}
	failOn := params.String("failOn")
	if failOn == "" {
		if params.Bool("failOnError") {
			failOn = "all"
		}
	}
	h, err := newErrorHandler(failOn)
	if err != nil {
		return nil, err
	}

	engine := ruleguard.NewEngine()
	engine.InferBuildContext()
	fset := token.NewFileSet()
	filePatterns := strings.Split(rulesFlag, ",")

	enabledGroups := make(map[string]bool)
	disabledGroups := make(map[string]bool)
	enabledTags := make(map[string]bool)
	disabledTags := make(map[string]bool)

	for _, g := range strings.Split(params.String("disable"), ",") {
		g = strings.TrimSpace(g)
		if strings.HasPrefix(g, "#") {
			disabledTags[strings.TrimPrefix(g, "#")] = true
			continue
		}

		disabledGroups[g] = true
	}
	flagEnable := params.String("enable")
	if flagEnable != "<all>" {
		for _, g := range strings.Split(flagEnable, ",") {
			g = strings.TrimSpace(g)
			if strings.HasPrefix(g, "#") {
				enabledTags[strings.TrimPrefix(g, "#")] = true
				continue
			}

			enabledGroups[g] = true
		}
	}

	if !enabledTags[linter.ExperimentalTag] {
		disabledTags[linter.ExperimentalTag] = true
	}

	inEnabledTags := func(g *ruleguard.GoRuleGroup) bool {
		for _, t := range g.DocTags {
			if enabledTags[t] {
				return true
			}
		}
		return false
	}
	inDisabledTags := func(g *ruleguard.GoRuleGroup) string {
		for _, t := range g.DocTags {
			if disabledTags[t] {
				return t
			}
		}
		return ""
	}

	loadContext := &ruleguard.LoadContext{
		Fset: fset,
		GroupFilter: func(g *ruleguard.GoRuleGroup) bool {
			enabled := flagEnable == "<all>" || enabledGroups[g.Name] || inEnabledTags(g)
			return enabled && !disabledGroups[g.Name] && inDisabledTags(g) == ""
		},
	}

	loaded := 0
	for _, filePattern := range filePatterns {
		filenames, err := filepath.Glob(strings.TrimSpace(filePattern))
		if err != nil {
			if !quiet {
				log.Printf("ruleguard init error: %+v", err)
			}
			continue
		}
		if len(filenames) == 0 {
			return nil, fmt.Errorf("ruleguard init error: no file matching '%s'", strings.TrimSpace(filePattern))
		}
		for _, filename := range filenames {
			data, err := os.ReadFile(filename)
			if err != nil {
				if h.failOnParseError(err) {
					return nil, fmt.Errorf("ruleguard init error: %+w", err)
				}
				if !quiet {
					log.Printf("ruleguard init error, skip %s: %+v", filename, err)
				}
			}
			if err := engine.Load(loadContext, filename, bytes.NewReader(data)); err != nil {
				if h.failOnParseError(err) {
					return nil, fmt.Errorf("ruleguard init error: %+w", err)
				}
				if !quiet {
					log.Printf("ruleguard init error, skip %s: %+v", filename, err)
				}
			}
			loaded++
		}
	}

	return func(f *ast.File) {
		if loaded == 0 {
			return
		}
		var r rgRun
		run := &ruleguard.RunContext{
			Debug:      params.String("debug"),
			DebugPrint: func(s string) { fmt.Fprintln(os.Stderr, s) },
			Pkg:        pass.Pkg, Types: pass.TypesInfo, Sizes: pass.TypesSizes, Fset: pass.Fset, TruncateLen: truncateLen,
			Report: func(data *ruleguard.ReportData) {
				x := rgReport{pos: data.Node.Pos(), message: data.Message}
				if fix := data.Suggestion; fix != nil && fix.Replacement != nil {
					x.fix = &analysis.TextEdit{Pos: fix.From, End: fix.To, NewText: fix.Replacement}
				}
				r.reports = append(r.reports, x)
			},
		}
		if err := engine.Run(run, f); err != nil {
			warn(Warning{Pos: f.Pos(), Text: fmt.Sprintf("execution error: %v", err)})
		}
		r.flush(warn)
	}, nil
}
