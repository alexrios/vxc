// Package gomoddirectives is the gomoddirectives analyzer of github.com/ldez/gomoddirectives v0.10.0, owned by vxc: it
// reports the go.mod directives golangci-lint's gomoddirectives forbids, read from the go.mod of the package's module.
package gomoddirectives

import (
	"fmt"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const (
	reasonExclude                    = "exclude directive is not allowed"
	reasonGoDebug                    = "godebug directive is not allowed"
	reasonGoVersion                  = "go directive (%s) doesn't match the pattern '%s'"
	reasonIgnore                     = "ignore directive is not allowed"
	reasonIgnoredByDefaultHiddenDirs = "files/directories starting with '.' and '_' are ignored by default"
	reasonIgnoredByDefaultDir        = "directories named '%s' are ignored by default"
	reasonReplace                    = "replacement are not allowed"
	reasonReplaceDuplicate           = "multiple replacement of the same module"
	reasonReplaceIdentical           = "the original module and the replacement are identical"
	reasonReplaceLocal               = "local replacement are not allowed"
	reasonRetract                    = "a comment is mandatory to explain why the version has been retracted"
	reasonTool                       = "tool directive is not allowed"
	reasonToolchain                  = "toolchain directive is not allowed"
	reasonToolchainPattern           = "toolchain directive (%s) doesn't match the pattern '%s'"
)

// Analyzer is gomoddirectives with golangci-lint's default settings.
var Analyzer = mustNew(typedapi.GomoddirectivesSettings{})

type result struct {
	reason string
	start  token.Position
}

type options struct {
	replaceAllowAll           bool
	replaceAllowList          []string
	replaceAllowLocal         bool
	excludeForbidden          bool
	ignoreForbidden           bool
	retractAllowNoExplanation bool
	toolchainForbidden        bool
	toolchainPattern          *regexp.Regexp
	toolForbidden             bool
	goDebugForbidden          bool
	goVersionPattern          *regexp.Regexp
	checkModulePath           bool
}

// New returns the analyzer for the settings; an invalid toolchain or go version pattern is an error.
func New(s typedapi.GomoddirectivesSettings) (*analysis.Analyzer, error) {
	toolchain, err := pattern(s.ToolchainPattern, "toolchain")
	if err != nil {
		return nil, err
	}
	goVersion, err := pattern(s.GoVersionPattern, "Go version")
	if err != nil {
		return nil, err
	}
	opts := options{
		replaceAllowAll:           s.ReplaceAllowAll,
		replaceAllowList:          s.ReplaceAllowList,
		replaceAllowLocal:         s.ReplaceLocal,
		excludeForbidden:          s.ExcludeForbidden,
		ignoreForbidden:           s.IgnoreForbidden,
		retractAllowNoExplanation: s.RetractAllowNoExplanation,
		toolchainForbidden:        s.ToolchainForbidden,
		toolchainPattern:          toolchain,
		toolForbidden:             s.ToolForbidden,
		goDebugForbidden:          s.GoDebugForbidden,
		goVersionPattern:          goVersion,
		checkModulePath:           s.CheckModulePath,
	}
	return analyzer(opts), nil
}

// Configure builds the analyzer from the linters.settings.gomoddirectives entries of the configuration.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeLoose[typedapi.GomoddirectivesSettings]("gomoddirectives", m)
	if err != nil {
		return nil, err
	}
	a, err := New(s)
	if err != nil {
		return nil, fmt.Errorf("gomoddirectives settings: %w", err)
	}
	return a, nil
}

func mustNew(s typedapi.GomoddirectivesSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

func pattern(expr, what string) (*regexp.Regexp, error) {
	var re *regexp.Regexp
	var err error
	if expr != "" {
		if re, err = regexp.Compile(expr); err != nil {
			err = fmt.Errorf("invalid %s pattern: %w", what, err)
		}
	}
	return re, err
}

func analyzer(opts options) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:       "gomoddirectives",
		Doc:        "reports go.mod directives golangci-lint's gomoddirectives forbids",
		ResultType: reflect.TypeFor[struct{}](),
		Run: func(pass *analysis.Pass) (any, error) {
			name, src, f, err := goMod(pass)
			if f == nil || err != nil {
				return struct{}{}, err
			}
			results := analyzeFile(f, opts)
			if len(results) == 0 {
				return struct{}{}, nil
			}
			last := 0
			for _, r := range results {
				last = max(last, r.start.Line)
			}
			tf := modTokenFile(pass.Fset, name, src, last)
			for _, r := range results {
				pass.Report(analysis.Diagnostic{Pos: tf.LineStart(r.start.Line) + token.Pos(r.start.Column-1), Message: r.reason})
			}
			return struct{}{}, nil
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

func modTokenFile(fset *token.FileSet, name string, src []byte, last int) *token.File {
	tf := fset.AddFile(name, -1, len(src))
	lines := []int{0}
	for i, c := range src {
		if len(lines) >= last {
			break
		}
		if c == '\n' && i+1 < len(src) {
			lines = append(lines, i+1)
		}
	}
	tf.SetLines(lines)
	return tf
}

func newResult(file *modfile.File, line *modfile.Line, reason string) result {
	return result{
		start:  token.Position{Filename: file.Syntax.Name, Line: line.Start.Line, Column: line.Start.LineRune},
		reason: reason,
	}
}

func analyzeFile(file *modfile.File, opts options) []result {
	checks := []func(*modfile.File, options) []result{
		checkModulePath,
		checkRetractDirectives,
		checkExcludeDirectives,
		checkToolDirectives,
		checkIgnoreDirectives,
		checkReplaceDirectives,
		checkToolchainDirective,
		checkGoDebugDirectives,
		checkGoVersionDirectives,
	}
	var results []result
	for _, check := range checks {
		results = append(results, check(file, opts)...)
	}
	return results
}

func checkModulePath(file *modfile.File, opts options) []result {
	if file.Module == nil || !opts.checkModulePath {
		return nil
	}
	if err := module.CheckPath(file.Module.Mod.Path); err != nil {
		return []result{newResult(file, file.Module.Syntax, err.Error())}
	}
	return nil
}

func checkGoVersionDirectives(file *modfile.File, opts options) []result {
	if file == nil || file.Go == nil || opts.goVersionPattern == nil || opts.goVersionPattern.MatchString(file.Go.Version) {
		return nil
	}
	return []result{newResult(file, file.Go.Syntax, fmt.Sprintf(reasonGoVersion, file.Go.Version, opts.goVersionPattern.String()))}
}

func checkToolchainDirective(file *modfile.File, opts options) []result {
	if file.Toolchain == nil {
		return nil
	}
	if opts.toolchainForbidden {
		return []result{newResult(file, file.Toolchain.Syntax, reasonToolchain)}
	}
	if opts.toolchainPattern == nil {
		return nil
	}
	if !opts.toolchainPattern.MatchString(file.Toolchain.Name) {
		return []result{newResult(file, file.Toolchain.Syntax, fmt.Sprintf(reasonToolchainPattern, file.Toolchain.Name, opts.toolchainPattern.String()))}
	}
	return nil
}

func checkRetractDirectives(file *modfile.File, opts options) []result {
	if opts.retractAllowNoExplanation {
		return nil
	}
	var results []result
	for _, retract := range file.Retract {
		if retract.Rationale != "" {
			continue
		}
		results = append(results, newResult(file, retract.Syntax, reasonRetract))
	}
	return results
}

func checkExcludeDirectives(file *modfile.File, opts options) []result {
	if !opts.excludeForbidden {
		return nil
	}
	var results []result
	for _, exclude := range file.Exclude {
		results = append(results, newResult(file, exclude.Syntax, reasonExclude))
	}
	return results
}

func checkIgnoreDirectives(file *modfile.File, opts options) []result {
	var results []result
	for _, value := range file.Ignore {
		for pathElement := range strings.SplitSeq(path.Clean(value.Path), "/") {
			if pathElement == "." {
				continue
			}
			switch {
			case pathElement == "vendor" || pathElement == "testdata":
				results = append(results, newResult(file, value.Syntax, fmt.Sprintf(reasonIgnoredByDefaultDir, pathElement)))
			case strings.HasPrefix(pathElement, ".") || strings.HasPrefix(pathElement, "_"):
				results = append(results, newResult(file, value.Syntax, reasonIgnoredByDefaultHiddenDirs))
			}
		}
	}
	if !opts.ignoreForbidden {
		return results
	}
	for _, exclude := range file.Ignore {
		results = append(results, newResult(file, exclude.Syntax, reasonIgnore))
	}
	return results
}

func checkToolDirectives(file *modfile.File, opts options) []result {
	if !opts.toolForbidden {
		return nil
	}
	var results []result
	for _, tool := range file.Tool {
		results = append(results, newResult(file, tool.Syntax, reasonTool))
	}
	return results
}

func checkReplaceDirectives(file *modfile.File, opts options) []result {
	var results []result
	uniqReplace := map[string]struct{}{}
	for _, replace := range file.Replace {
		if reason := checkReplaceDirective(opts, replace); reason != "" {
			results = append(results, newResult(file, replace.Syntax, reason))
			continue
		}
		if replace.Old.Path == replace.New.Path && replace.Old.Version == replace.New.Version {
			results = append(results, newResult(file, replace.Syntax, reasonReplaceIdentical))
			continue
		}
		if _, ok := uniqReplace[replace.Old.Path+replace.Old.Version]; ok {
			results = append(results, newResult(file, replace.Syntax, reasonReplaceDuplicate))
		}
		uniqReplace[replace.Old.Path+replace.Old.Version] = struct{}{}
	}
	return results
}

func checkReplaceDirective(opts options, r *modfile.Replace) string {
	if opts.replaceAllowAll {
		return ""
	}
	if strings.TrimSpace(r.New.Version) == "" {
		if opts.replaceAllowLocal {
			return ""
		}
		return fmt.Sprintf("%s: %s", reasonReplaceLocal, r.Old.Path)
	}
	if slices.Contains(opts.replaceAllowList, r.Old.Path) {
		return ""
	}
	return fmt.Sprintf("%s: %s", reasonReplace, r.Old.Path)
}

func checkGoDebugDirectives(file *modfile.File, opts options) []result {
	if !opts.goDebugForbidden {
		return nil
	}
	var results []result
	for _, goDebug := range file.Godebug {
		results = append(results, newResult(file, goDebug.Syntax, reasonGoDebug))
	}
	return results
}
