package app

import (
	"bytes"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/golang"
	"github.com/versatile-sh/vxc/lint/service"
)

type scannedToken struct {
	tok  token.Token
	lit  string
	line int
	col  int
}

func isCommentOnlyEdit(before, after []byte) bool {
	if hasCgoImport(before) || hasCgoImport(after) {
		return false
	}
	beforeToks, ok := scanGoTokens(before)
	if !ok {
		return false
	}
	afterToks, ok := scanGoTokens(after)
	if !ok {
		return false
	}
	if len(beforeToks) != len(afterToks) {
		return false
	}
	for i := range beforeToks {
		bt, at := beforeToks[i], afterToks[i]
		if bt.tok != at.tok || bt.line != at.line {
			return false
		}
		if bt.tok != token.COMMENT {
			if bt.lit != at.lit {
				return false
			}
			if (bt.tok != token.SEMICOLON || bt.lit != "\n") && bt.col != at.col {
				return false
			}
			continue
		}
		if bt.lit == at.lit {
			continue
		}
		if isDirectiveComment(bt.lit) || isDirectiveComment(at.lit) {
			return false
		}
		if strings.Count(bt.lit, "\n") != strings.Count(at.lit, "\n") {
			return false
		}
	}
	return true
}

func scanGoTokens(src []byte) ([]scannedToken, bool) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	var hasErr bool
	s.Init(file, src, func(token.Position, string) {
		hasErr = true
	}, scanner.ScanComments)

	var toks []scannedToken
	for {
		pos, tok, lit := s.Scan()
		if hasErr {
			return nil, false
		}
		if tok == token.EOF {
			break
		}
		p := file.PositionFor(pos, false)
		toks = append(toks, scannedToken{
			tok:  tok,
			lit:  lit,
			line: p.Line,
			col:  p.Column,
		})
	}
	return toks, !hasErr
}

func hasCgoImport(src []byte) bool {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ImportsOnly)
	if err != nil || f == nil {
		return true
	}
	for _, imp := range f.Imports {
		if imp.Path == nil {
			continue
		}
		if imp.Path.Value == `"C"` || imp.Path.Value == "`C`" {
			return true
		}
	}
	return false
}

func isDirectiveComment(lit string) bool {
	switch {
	case strings.HasPrefix(lit, "//"):
		body := lit[2:]
		for _, prefix := range []string{"go:", "line", "export", "extern", "sys", "cgo", "#cgo"} {
			if strings.HasPrefix(body, prefix) {
				return true
			}
		}
		trimmed := strings.TrimLeft(body, " \t")
		for _, prefix := range []string{"nolint", "+build", "#cgo", "Code generated"} {
			if strings.HasPrefix(trimmed, prefix) {
				return true
			}
		}
	case strings.HasPrefix(lit, "/*"):
		body := lit[2:]
		if strings.HasPrefix(body, "line") {
			return true
		}
		trimmed := strings.TrimLeft(body, " \t")
		if strings.HasPrefix(trimmed, "nolint") {
			return true
		}
	}
	return false
}

func captureFixBaselines(fixes []port.SuggestedFix) map[string][]byte {
	baselines := make(map[string][]byte, len(fixes))
	for _, fix := range fixes {
		if len(fix.Edits) == 0 {
			return nil
		}
		mutates := false
		for _, te := range fix.Edits {
			p := cleanAbs(te.File)
			if p == "" || !strings.HasSuffix(p, ".go") {
				return nil
			}
			data, ok := baselines[p]
			if !ok {
				var err error
				data, err = os.ReadFile(filepath.Clean(p))
				if err != nil {
					return nil
				}
				baselines[p] = data
			}
			if te.Start < 0 || te.Start > te.End || te.End > len(data) {
				return nil
			}
			if !bytes.Equal(data[te.Start:te.End], te.NewText) {
				mutates = true
			}
		}
		if !mutates {
			return nil
		}
	}
	return baselines
}

func allCommentOnlyEdits(changed []string, before map[string][]byte) bool {
	if len(changed) == 0 || len(before) == 0 {
		return false
	}
	for _, file := range changed {
		if !strings.HasSuffix(file, ".go") {
			return false
		}
		prev, ok := before[file]
		if !ok {
			return false
		}
		after, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return false
		}
		if !isCommentOnlyEdit(prev, after) {
			return false
		}
	}
	return true
}

type relatedKey struct {
	pos  token.Position
	rule string
}

func dropAppliedFindings(findings []port.Finding, tracked []trackedFinding) []port.Finding {
	if len(findings) == 0 || len(tracked) == 0 {
		return findings
	}
	applied := make(map[port.Finding]int)
	appliedMain := make(map[relatedKey]bool)
	for _, item := range tracked {
		if len(item.fixes) > 0 && len(item.fixes[0].Edits) > 0 {
			applied[item.finding]++
			appliedMain[relatedKey{pos: item.finding.Pos, rule: item.finding.Rule}] = true
		}
	}
	if len(applied) == 0 {
		return findings
	}
	out := make([]port.Finding, 0, len(findings))
	for _, f := range findings {
		if applied[f] > 0 {
			applied[f]--
			continue
		}
		if f.IsRelated() && appliedMain[relatedKey{pos: f.Main, rule: f.Rule}] {
			continue
		}
		out = append(out, f)
	}
	return out
}

func (t Tool) convergeCommentOnly(rc *lintRunCtx, po passOutcome, changed []string) (passOutcome, bool) {
	findings := dropAppliedFindings(po.res.Findings, po.trackedFixes)
	if len(rc.chosen) > 0 {
		changedCanonical := make([]string, 0, len(changed))
		for _, f := range changed {
			if c := canonicalPath(f); c != "" {
				changedCanonical = append(changedCanonical, c)
			}
		}
		slices.Sort(changedCanonical)
		changedCanonical = slices.Compact(changedCanonical)
		if len(changedCanonical) == 0 {
			return passOutcome{}, false
		}
		fileSet := stringSet(changedCanonical)
		var syntaxErr syncBuffer
		freshSyntax, ok := runSyntaxOnly(rc, changedCanonical, &syntaxErr)
		if !ok {
			return passOutcome{}, false
		}
		oldSyntax := make(map[port.Finding]int)
		for _, f := range po.syntaxFindings {
			if f.Pos.Filename != "" && fileSet[canonicalPath(f.Pos.Filename)] {
				oldSyntax[f]++
			}
		}
		if len(oldSyntax) > 0 {
			kept := make([]port.Finding, 0, len(findings))
			for _, f := range findings {
				if oldSyntax[f] > 0 {
					oldSyntax[f]--
					continue
				}
				kept = append(kept, f)
			}
			findings = kept
		}
		findings = append(findings, freshSyntax...)
		port.SortFindings(findings)
	}
	po.res.Findings = findings
	return po, true
}

func runSyntaxOnly(rc *lintRunCtx, files []string, errOut io.Writer) ([]port.Finding, bool) {
	found := 0
	excluded, kept := excludedBy(rc.cfg), rc.within.keeper(rc.scope.keeper())
	feed := scopedFeed(rc.root, workdir(), files, excluded, kept, &found)
	build := golang.NewBuild(rc.buildTags, os.Environ())
	shallow := !rc.fullParse && (rc.cfg == nil || !rc.cfg.FullParse)
	led := newLedger(nolintNames(rc.deleg))
	filter, filterBodies := newFilter(rc.cfg, rc.chosen, rc.ignoreNolint, led)
	judged := judging(rc.cfg) && !rc.ignoreNolint
	var results *cache.Run
	if resultCache(rc.noCache, rc.cfg) {
		results = openCache(cacheRun{
			dir:             rc.cacheDir,
			root:            rc.root,
			modRoot:         rc.modRoot,
			modPath:         rc.mod,
			build:           build,
			shallow:         shallow,
			ignoreNolint:    rc.ignoreNolint,
			judged:          judged,
			golangciNolint:  rc.deleg != nil,
			physical:        rc.physical,
			reportGenerated: rc.generated == "disable",
			cfg:             rc.cfg,
			chosen:          rc.chosen,
		}, errOut)
		if results != nil {
			results.Retain = true
		}
	}
	var clock port.Clock
	if rc.timings {
		clock = time.Now
	}
	res := service.LintFeed(feed, service.Options{
		Clock:           clock,
		Rules:           rc.chosen,
		Load:            build.Load,
		LoadInto:        build.LoadInto,
		Workers:         rc.workers,
		Module:          golang.Module{Root: rc.modRoot, Path: rc.mod},
		Filter:          filter,
		FilterBodies:    filterBodies,
		Shallow:         true,
		ParseAllBodies:  !shallow,
		Physical:        rc.physical,
		FailUnreadable:  rc.failUnreadable,
		ReportGenerated: rc.generated == "disable",
		Cache:           results,
		Judged:          judged,
	})
	closeCache(results, errOut)
	if len(res.Errors) > 0 {
		return nil, false
	}
	findings := dropGenerated(rc.generated, res.Findings, errOut)
	findings = slices.DeleteFunc(findings, func(f port.Finding) bool { return f.Rule == unknownRule })
	findings = rc.within.findings(rc.scope.findings(findings))
	return findings, true
}
