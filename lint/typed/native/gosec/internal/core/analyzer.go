// Package core holds the analyzer core of the gosec port.
package core

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

const (
	aliasOfAllRules = "*"
	directivePrefix = "//gosec:disable"
)

type ignore struct {
	start, end int
	rules      map[string]bool
}

type ignores map[string][]ignore

func parseLine(line string) (int, int) {
	first, last, ranged := strings.Cut(line, "-")
	start, err := strconv.Atoi(first)
	if err != nil {
		start = 0
	}
	end := start
	if ranged {
		if e, err := strconv.Atoi(last); err == nil {
			end = e
		}
	}
	return start, end
}

func (i ignores) add(file string, start, end int, rules map[string]bool) {
	is := i[file]
	for _, ig := range is {
		if ig.start <= start && ig.end >= end {
			for r := range rules {
				ig.rules[r] = true
			}
			return
		}
	}
	ig := ignore{start: start, end: end, rules: map[string]bool{}}
	for r := range rules {
		ig.rules[r] = true
	}
	i[file] = append(is, ig)
}

func (i ignores) ignored(file, line, ruleID string) bool {
	start, end := parseLine(line)
	for _, ig := range i[file] {
		if ig.start <= start && ig.end >= end || start <= ig.start && end >= ig.end {
			return ig.rules[aliasOfAllRules] || ig.rules[ruleID]
		}
	}
	return false
}

// Context is what a rule reads of the file it is matched in.
type Context struct {
	FileSet      *token.FileSet
	Info         *types.Info
	Pkg          *types.Package
	PkgFiles     []*ast.File
	Root         *ast.File
	Imports      *importTracker
	Config       Config
	PassedValues map[string]any
	Memo         *Memo
	callCache    map[ast.Node]callInfo
}

// GetFileAtNodePos returns the file of node in the file set.
func (ctx *Context) GetFileAtNodePos(node ast.Node) *token.File {
	return ctx.FileSet.File(node.Pos())
}

// NewIssue returns the issue of ruleID at node.
func (ctx *Context) NewIssue(node ast.Node, ruleID, desc string, severity, confidence issue.Score) *issue.Issue {
	return issue.New(ctx.GetFileAtNodePos(node), node, ruleID, desc, severity, confidence)
}

// Package is the type-checked package a check runs on.
type Package struct {
	Fset  *token.FileSet
	Files []*ast.File
	Types *types.Package
	Info  *types.Info
	Sizes types.Sizes
	SSA   *buildssa.SSA
}

// Analyzer runs the loaded rules and SSA analyzers of one configuration on a package at a time.
type Analyzer struct {
	config      Config
	ignoreNosec bool
	showIgnored bool
	nosecTags   [2]string
	requireIDs  bool
	requireWhy  bool
	rules       []RuleSpec
	analyzers   []*analysis.Analyzer
	memo        *Memo
}

// RuleSpec is one rule to load: its id and the builder of a fresh instance for each package.
type RuleSpec struct {
	ID      string
	Builder RuleBuilder
}

// NewAnalyzer returns the analyzer of conf that runs rules and analyzers.
func NewAnalyzer(conf Config, rules []RuleSpec, analyzers []*analysis.Analyzer) *Analyzer {
	a := &Analyzer{config: conf, rules: rules, analyzers: analyzers, memo: newMemo()}
	a.ignoreNosec = globalEnabled(conf, Nosec)
	a.showIgnored = globalEnabled(conf, showIgnored)
	a.requireIDs = globalEnabled(conf, noSecRequireRules)
	a.requireWhy = globalEnabled(conf, noSecRequireJustification)
	def := noSecTag(string(Nosec))
	if tag, err := conf.GetGlobal(Nosec); err == nil {
		def = noSecTag(tag)
	}
	alt := def
	if tag, err := conf.GetGlobal(noSecAlternative); err == nil {
		alt = noSecTag(tag)
	}
	a.nosecTags = [2]string{def, alt}
	return a
}

func globalEnabled(conf Config, option GlobalOption) bool {
	enabled, err := conf.IsGlobalEnabled(option)
	return err == nil && enabled
}

// Check returns the issues of pkg, the suppressed ones left out unless the configuration shows them.
func (a *Analyzer) Check(pkg Package) []*issue.Issue {
	var issues []*issue.Issue
	all := ignores{}
	if len(a.rules) > 0 || len(a.analyzers) > 0 {
		issues = a.checkRules(pkg, all)
	}
	if len(a.analyzers) > 0 && pkg.SSA != nil {
		issues = append(issues, a.checkAnalyzers(pkg, all)...)
	}
	return issues
}

func (a *Analyzer) ruleset() ruleSet {
	rs := newRuleSet()
	for _, r := range a.rules {
		rule, nodes := r.Builder(r.ID, a.config)
		rs.Register(rule, nodes...)
	}
	return rs
}

func (a *Analyzer) checkRules(pkg Package, all ignores) []*issue.Issue {
	var rs ruleSet
	if len(a.rules) > 0 {
		rs = a.ruleset()
	}
	v := &visitor{analyzer: a, ruleset: rs}
	callCache := map[ast.Node]callInfo{}
	for _, file := range pkg.Files {
		tf := pkg.Fset.File(file.Pos())
		if tf == nil || filepath.Ext(tf.Name()) != ".go" {
			continue
		}
		v.context = &Context{
			FileSet:      pkg.Fset,
			Config:       a.config,
			Root:         file,
			Info:         pkg.Info,
			Pkg:          pkg.Types,
			PkgFiles:     pkg.Files,
			Imports:      newImportTracker(),
			PassedValues: map[string]any{},
			Memo:         a.memo,
			callCache:    callCache,
		}
		v.ignores = ignores{}
		if !a.ignoreNosec && a.mayIgnore(file) {
			v.updateIgnores(ast.NewCommentMap(pkg.Fset, file, file.Comments))
		}
		if len(rs.Rules) > 0 {
			ast.Walk(v, file)
		}
		for name, is := range v.ignores {
			all[name] = is
		}
	}
	return v.issues
}

func (a *Analyzer) mayIgnore(file *ast.File) bool {
	for _, g := range file.Comments {
		for _, c := range g.List {
			if strings.Contains(c.Text, a.nosecTags[0]) || strings.Contains(c.Text, a.nosecTags[1]) || strings.HasPrefix(c.Text, directivePrefix) {
				return true
			}
		}
	}
	return false
}

func (a *Analyzer) checkAnalyzers(pkg Package, all ignores) []*issue.Issue {
	result := &ssautil.SSAAnalyzerResult{SSA: pkg.SSA, Shared: ssautil.NewPackageAnalysisCache(pkg.SSA)}
	var issues []*issue.Issue
	for _, an := range a.analyzers {
		pass := &analysis.Pass{
			Analyzer:   an,
			Fset:       pkg.Fset,
			Files:      pkg.Files,
			Pkg:        pkg.Types,
			TypesInfo:  pkg.Info,
			TypesSizes: pkg.Sizes,
			ResultOf:   map[*analysis.Analyzer]any{buildssa.Analyzer: result},
			Report:     func(analysis.Diagnostic) {},
		}
		out, err := an.Run(pass)
		if err != nil {
			continue
		}
		found, ok := out.([]*issue.Issue)
		if !ok {
			continue
		}
		for _, i := range found {
			issues = a.update(i, issues, all)
		}
	}
	return issues
}

func findNoSecDirective(group *ast.CommentGroup, tags [2]string) (bool, string) {
	if group == nil {
		return false, ""
	}
	text := group.Text()
	for _, tag := range tags {
		if found, args := findNoSecTag(text, tag); found {
			return true, args
		}
	}
	for _, c := range group.List {
		if after, ok := strings.CutPrefix(c.Text, directivePrefix); ok {
			if len(after) == 0 || after[0] == ' ' {
				return true, strings.TrimSpace(after)
			}
		}
	}
	return false, ""
}

func findNoSecTag(text, tag string) (bool, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return false, ""
	}
	if strings.HasPrefix(text, tag) {
		return true, text[len(tag):]
	}
	if idx := strings.Index(text, tag); idx > 0 {
		for i := idx - 1; i >= 0; i-- {
			if text[i] == '\n' {
				return true, text[idx+len(tag):]
			}
			if text[i] != ' ' && text[i] != '\t' {
				break
			}
		}
	}
	return false, ""
}

type visitor struct {
	analyzer *Analyzer
	ruleset  ruleSet
	context  *Context
	ignores  ignores
	issues   []*issue.Issue
}

func (v *visitor) Visit(n ast.Node) ast.Visitor {
	if f, ok := n.(*ast.File); ok {
		v.context.Imports.TrackFile(f)
	}
	for _, rule := range v.ruleset.RegisteredFor(n) {
		found, err := rule.Match(n, v.context)
		if err != nil && found == nil {
			continue
		}
		v.issues = v.analyzer.update(found, v.issues, v.ignores)
	}
	return v
}

func (v *visitor) updateIgnores(comments ast.CommentMap) {
	nodes := make([]ast.Node, 0, len(comments))
	for n := range comments {
		nodes = append(nodes, n)
	}
	slices.SortFunc(nodes, func(a, b ast.Node) int { return int(a.Pos()) - int(b.Pos()) })
	for _, n := range nodes {
		v.updateIgnoredRulesForNode(n, comments[n])
	}
}

func (v *visitor) updateIgnoredRulesForNode(n ast.Node, groups []*ast.CommentGroup) {
	rules, group := v.ignore(groups)
	if len(rules) == 0 {
		return
	}
	startPos, endPos := n.Pos(), n.End()
	if group != nil {
		startPos = min(startPos, group.Pos())
		endPos = max(endPos, group.End())
	}
	fset := v.context.FileSet
	v.ignores.add(fset.File(startPos).Name(), fset.File(startPos).Line(startPos), fset.File(endPos).Line(endPos), rules)
}

func (v *visitor) ignore(groups []*ast.CommentGroup) (map[string]bool, *ast.CommentGroup) {
	a := v.analyzer
	for _, group := range groups {
		found, args := findNoSecDirective(group, a.nosecTags)
		if !found {
			continue
		}
		justification := ""
		hasJustificationDelim := false
		if idx := strings.Index(args, "--"); idx > -1 {
			hasJustificationDelim = true
			justification = strings.TrimSpace(strings.TrimLeft(args[idx+2:], "-"))
			args = args[:idx]
		}
		directive := strings.TrimSpace(args)
		ignored := map[string]bool{}
		if len(directive) != 0 && directive != "block" {
			for i := 0; i < len(directive); {
				if directive[i] == 'G' && i+4 <= len(directive) && isRuleNumber(directive[i+1:i+4]) {
					ignored[directive[i:i+4]] = true
					i += 4
					continue
				}
				i++
			}
		}
		naked := len(ignored) == 0
		if a.requireIDs && naked || a.requireWhy && (!hasJustificationDelim || justification == "") {
			continue
		}
		if naked {
			ignored[aliasOfAllRules] = true
		}
		return ignored, group
	}
	return nil, nil
}

func isRuleNumber(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (a *Analyzer) update(found *issue.Issue, issues []*issue.Issue, ignores ignores) []*issue.Issue {
	if found == nil {
		return issues
	}
	ignored := ignores.ignored(found.File, found.Line, found.RuleID)
	if a.showIgnored {
		found.NoSec = ignored
	}
	if !ignored || a.showIgnored || a.ignoreNosec {
		issues = append(issues, found)
	}
	return issues
}
