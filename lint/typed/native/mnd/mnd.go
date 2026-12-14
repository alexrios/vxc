// Package mnd is the mnd linter of github.com/tommy-muehle/go-mnd/v2 v2.5.1, owned by vxc: a number literal used as an
// argument, a case, a condition, an operand, a return value or an assigned value, with golangci-lint's mnd settings.
package mnd

import (
	"go/ast"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const (
	doc            = "magic number detector"
	defaultChecks  = "argument,case,condition,operation,return,assign"
	ignoredFilesRe = `_test.go`
)

// Analyzer is the mnd analyzer with the default settings.
var Analyzer = New(typedapi.MndSettings{})

// New returns the analyzer for the given settings: an empty list keeps the default of its setting.
func New(s typedapi.MndSettings) *analysis.Analyzer {
	flags := map[string]string{
		"checks":            defaultChecks,
		"ignored-files":     "",
		"ignored-functions": "",
		"ignored-numbers":   "",
	}
	for k, v := range map[string][]string{"checks": s.Checks, "ignored-numbers": s.IgnoredNumbers, "ignored-files": s.IgnoredFiles, "ignored-functions": s.IgnoredFunctions} {
		if len(v) > 0 {
			flags[k] = strings.Join(v, ",")
		}
	}
	return &analysis.Analyzer{
		Name:             "mnd",
		Doc:              doc,
		Run:              func(pass *analysis.Pass) (any, error) { return run(pass, flags) },
		Requires:         []*analysis.Analyzer{inspect.Analyzer},
		RunDespiteErrors: true,
	}
}

// Configure builds the analyzer from a linters.settings.mnd entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.MndSettings]("mnd", m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

type checker interface {
	nodeFilter() []ast.Node
	check(n ast.Node)
}

func run(pass *analysis.Pass, flags map[string]string) (any, error) {
	conf := withOptions(
		withCustomChecks(flags["checks"]),
		withIgnoredFiles(flags["ignored-files"]),
		withIgnoredFunctions(flags["ignored-functions"]),
		withIgnoredNumbers(flags["ignored-numbers"]),
	)

	var checkers []checker
	if conf.isCheckEnabled(argumentCheck) {
		checkers = append(checkers, newArgumentAnalyzer(pass, conf))
	}
	if conf.isCheckEnabled(caseCheck) {
		checkers = append(checkers, newCaseAnalyzer(pass, conf))
	}
	if conf.isCheckEnabled(conditionCheck) {
		checkers = append(checkers, newConditionAnalyzer(pass, conf))
	}
	if conf.isCheckEnabled(operationCheck) {
		checkers = append(checkers, newOperationAnalyzer(pass, conf))
	}
	if conf.isCheckEnabled(returnCheck) {
		checkers = append(checkers, newReturnAnalyzer(pass, conf))
	}
	if conf.isCheckEnabled(assignCheck) {
		checkers = append(checkers, newAssignAnalyzer(pass, conf))
	}

	i := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	for _, c := range checkers {
		i.Preorder(c.nodeFilter(), func(node ast.Node) {
			for _, exclude := range conf.ignoredFiles {
				if exclude.String() == "" {
					continue
				}
				if exclude.MatchString(pass.Fset.Position(node.Pos()).Filename) {
					return
				}
			}
			c.check(node)
		})
	}

	return nil, nil
}

type config struct {
	checks           map[string]bool
	ignoredNumbers   map[string]struct{}
	ignoredFunctions []*regexp.Regexp
	ignoredFiles     []*regexp.Regexp
}

type option func(c *config)

func defaultConfig() *config {
	return &config{
		checks: map[string]bool{},
		ignoredNumbers: map[string]struct{}{
			"0":   {},
			"0.0": {},
			"1":   {},
			"1.0": {},
		},
		ignoredFiles: []*regexp.Regexp{
			regexp.MustCompile(ignoredFilesRe),
		},
		ignoredFunctions: []*regexp.Regexp{
			regexp.MustCompile(`time.Date`),
			regexp.MustCompile(`strconv.FormatInt`),
			regexp.MustCompile(`strconv.FormatUint`),
			regexp.MustCompile(`strconv.FormatFloat`),
			regexp.MustCompile(`strconv.ParseInt`),
			regexp.MustCompile(`strconv.ParseUint`),
			regexp.MustCompile(`strconv.ParseFloat`),
		},
	}
}

func withOptions(options ...option) *config {
	c := defaultConfig()
	for _, o := range options {
		o(c)
	}
	return c
}

func withIgnoredFunctions(excludes string) option {
	return func(c *config) {
		for _, exclude := range strings.Split(excludes, ",") {
			if exclude == "" {
				continue
			}
			c.ignoredFunctions = append(c.ignoredFunctions, regexp.MustCompile(exclude))
		}
	}
}

func withIgnoredFiles(excludes string) option {
	return func(c *config) {
		for _, exclude := range strings.Split(excludes, ",") {
			if exclude == "" {
				continue
			}
			c.ignoredFiles = append(c.ignoredFiles, regexp.MustCompile(exclude))
		}
	}
}

func withIgnoredNumbers(numbers string) option {
	return func(c *config) {
		for _, number := range strings.Split(numbers, ",") {
			if number == "" {
				continue
			}
			c.ignoredNumbers[strings.ReplaceAll(number, "_", "")] = struct{}{}
		}
	}
}

func withCustomChecks(checks string) option {
	return func(c *config) {
		if checks == "" {
			return
		}
		for name := range c.checks {
			c.checks[name] = false
		}
		for _, name := range strings.Split(checks, ",") {
			if name == "" {
				continue
			}
			c.checks[name] = true
		}
	}
}

func (c *config) isCheckEnabled(name string) bool {
	return c.checks[name]
}

func (c *config) isIgnoredNumber(number string) bool {
	_, ok := c.ignoredNumbers[strings.ReplaceAll(number, "_", "")]
	return ok
}

func (c *config) isIgnoredFunction(f string) bool {
	for _, pattern := range c.ignoredFunctions {
		if pattern.MatchString(f) {
			return true
		}
	}
	return false
}
