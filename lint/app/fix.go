package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/golang"
	"github.com/versatile-sh/vxc/lint/internal/fixapply"
	"github.com/versatile-sh/vxc/lint/rules"
)

const (
	defaultMaxPasses = 5
	maxPassesLimit   = 10
)

type fixOptions struct {
	enabled   bool
	diff      bool
	maxPasses int
}

func parseFixOptions(fs *flag.FlagSet, fix, diff bool, maxPasses int) (fixOptions, error) {
	if diff && !fix {
		return fixOptions{}, errors.New("vxlint: -diff requires -fix")
	}
	given := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "max-passes" {
			given = true
		}
	})
	if given {
		if maxPasses < 1 || maxPasses > maxPassesLimit {
			return fixOptions{}, fmt.Errorf("vxlint: -max-passes must be between 1 and %d, got %d", maxPassesLimit, maxPasses)
		}
	}
	if !fix {
		return fixOptions{}, nil
	}
	if diff {
		return fixOptions{enabled: true, diff: true, maxPasses: 1}, nil
	}
	if !given {
		maxPasses = defaultMaxPasses
	}
	return fixOptions{enabled: true, diff: false, maxPasses: maxPasses}, nil
}

func dropExcludedTracked(cfg *rules.Config, rel, file string, in []trackedFinding) []trackedFinding {
	if cfg == nil || len(cfg.Exclusions) == 0 || len(in) == 0 {
		return in
	}
	lineAt := sourceLines(file, nil)
	out := in[:0]
	for _, item := range in {
		k := item.finding
		if !cfg.Excluding(k.Rule, rel, k.Message, lineAt(k.Pos.Line)) {
			out = append(out, item)
		}
	}
	return out
}

func levelledTracked(cfg *rules.Config, rel string, in []trackedFinding) []trackedFinding {
	if cfg == nil {
		return in
	}
	out := in[:0]
	for _, item := range in {
		switch cfg.Level(item.finding.Rule, rel) {
		case config.Warn:
			item.finding.Severity = port.Warn
			out = append(out, item)
		case config.Error:
			out = append(out, item)
		}
	}
	return out
}

func severitiesTracked(cfg *rules.Config, rel, file string, in []trackedFinding) []trackedFinding {
	if cfg == nil || len(cfg.Severities) == 0 {
		return in
	}
	lineAt := sourceLines(file, nil)
	for i := range in {
		k := in[i].finding
		if lv, ok := cfg.SeverityOf(k.Rule, rel, k.Message, lineAt(k.Pos.Line)); ok {
			in[i].finding.Severity = port.Error
			if lv == config.Warn {
				in[i].finding.Severity = port.Warn
			}
		}
	}
	return in
}

func dropGeneratedTracked(mode string, items []trackedFinding, errOut io.Writer) []trackedFinding {
	if mode == "" || mode == "disable" || len(items) == 0 {
		return items
	}
	generated := map[string]bool{}
	for _, item := range items {
		name := item.finding.Pos.Filename
		if _, seen := generated[name]; seen || filepath.Base(name) == "go.mod" {
			continue
		}
		src, err := os.ReadFile(filepath.Clean(name))
		if err == nil {
			generated[name], err = golang.GeneratedUnder(mode, name, src)
		}
		if err != nil {
			fmt.Fprintf(errOut, "warning: exclusions.generated %s: %v; no finding is dropped as generated, as golangci-lint does\n", mode, err)
			return items
		}
	}
	return slices.DeleteFunc(items, func(item trackedFinding) bool { return generated[item.finding.Pos.Filename] })
}

func scopeTracked(within pathScope, scope newCode, items []trackedFinding) []trackedFinding {
	if !within.on() && !scope.on() {
		return items
	}
	kept := items[:0:0]
	for _, item := range items {
		f := item.finding
		if within.on() && !within.has(f.Pos.Filename) {
			continue
		}
		if scope.on() && !scope.changes.Has(scope.rel(f.Pos.Filename), f.Pos.Line) {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

func collectFixes(items []trackedFinding) []port.SuggestedFix {
	if len(items) == 0 {
		return nil
	}
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(a, b trackedFinding) int {
		return port.CompareFindings(&a.finding, &b.finding)
	})
	var fixes []port.SuggestedFix
	for _, item := range ordered {
		if len(item.fixes) > 0 {
			fixes = append(fixes, item.fixes[0])
		}
	}
	return fixes
}

type cycleTracker struct {
	seen map[string]map[[32]byte]bool
}

func (c *cycleTracker) seed(hashes map[string][32]byte, fixes []port.SuggestedFix) {
	var files []string
	for _, fix := range fixes {
		for _, edit := range fix.Edits {
			files = append(files, edit.File)
		}
	}
	c.seedFiles(hashes, files)
}

func (c *cycleTracker) seedFiles(hashes map[string][32]byte, files []string) {
	if len(files) == 0 {
		return
	}
	if c.seen == nil {
		c.seen = map[string]map[[32]byte]bool{}
	}
	for _, raw := range files {
		path := filepath.Clean(raw)
		if _, ok := c.seen[path]; ok {
			continue
		}
		h, ok := hashes[path]
		if !ok {
			h, ok = hashes[raw]
		}
		if !ok {
			if data, err := os.ReadFile(path); err == nil {
				h = sha256.Sum256(data)
				ok = true
			}
		}
		if ok {
			c.seen[path] = map[[32]byte]bool{h: true}
		}
	}
}

func (c *cycleTracker) recordAndCheck(files []string) (string, bool) {
	if c.seen == nil {
		c.seen = map[string]map[[32]byte]bool{}
	}
	for _, raw := range files {
		path := filepath.Clean(raw)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		h := sha256.Sum256(data)
		set := c.seen[path]
		if set == nil {
			set = map[[32]byte]bool{}
			c.seen[path] = set
		}
		if set[h] {
			return path, true
		}
		set[h] = true
	}
	return "", false
}

func combineDiffs(fixDiff, fmtDiff []byte) []byte {
	if len(fixDiff) == 0 {
		return fmtDiff
	}
	if len(fmtDiff) == 0 {
		return fixDiff
	}
	sections := map[string][]byte{}
	add := func(raw []byte, overwrite bool) {
		for _, part := range splitDiffSections(raw) {
			key := diffSectionKey(part)
			if _, exists := sections[key]; !exists || overwrite {
				sections[key] = part
			}
		}
	}
	add(fmtDiff, true)
	add(fixDiff, true)
	keys := make([]string, 0, len(sections))
	for k := range sections {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var buf bytes.Buffer
	for _, k := range keys {
		buf.Write(sections[k])
	}
	return buf.Bytes()
}

func splitDiffSections(raw []byte) [][]byte {
	const marker = "\ndiff "
	var parts [][]byte
	for len(raw) > 0 {
		idx := bytes.Index(raw, []byte(marker))
		if idx < 0 {
			parts = append(parts, raw)
			break
		}
		parts = append(parts, raw[:idx+1])
		raw = raw[idx+1:]
	}
	return parts
}

func diffSectionKey(part []byte) string {
	line, _, _ := strings.Cut(string(part), "\n")
	return line
}

func cleanAbs(p string) string {
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

func mergeUniqueSorted(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make([]string, 0, len(a)+len(b))
	for _, p := range a {
		if c := cleanAbs(p); c != "" {
			out = append(out, c)
		}
	}
	for _, p := range b {
		if c := cleanAbs(p); c != "" {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func formatterFlaggedFiles(findings []port.Finding, fmtNames []string) []string {
	if len(findings) == 0 || len(fmtNames) == 0 {
		return nil
	}
	var out []string
	for _, f := range findings {
		if slices.Contains(fmtNames, f.Rule) && f.Pos.Filename != "" {
			out = append(out, filepath.Clean(f.Pos.Filename))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (t Tool) runFormatFix(rc *lintRunCtx, files []string, diffOnly bool) ([]string, []byte, error) {
	names := formatterNames(rc.deleg)
	var cfgPath string
	if rc.deleg != nil {
		cfgPath = rc.deleg.config
	}
	var (
		changed   []string
		diffBytes []byte
		err       error
	)
	switch {
	case t.FormatFixFiles != nil:
		if len(files) == 0 {
			return nil, nil, nil
		}
		changed, diffBytes, err = t.FormatFixFiles(rc.root, cfgPath, names, files, rc.generated, diffOnly)
	case t.FormatFix != nil && rc.deleg != nil && len(names) > 0:
		if t.Format != nil && len(files) == 0 {
			return nil, nil, nil
		}
		changed, diffBytes, err = t.FormatFix(rc.root, rc.deleg.config, names, rc.generated, diffOnly)
	default:
		return nil, nil, nil
	}
	if se, ok := errors.AsType[interface {
		error
		ExitStatus() int
	}](err); ok {
		return nil, nil, configError{err: se, code: se.ExitStatus()}
	}
	return changed, diffBytes, err
}

func (t Tool) runFixMode(rc *lintRunCtx, opts fixOptions, out, errOut io.Writer) error {
	if opts.diff {
		return t.runFixDiff(rc, out, errOut)
	}
	return t.runFixWrite(rc, opts.maxPasses, out, errOut)
}

func (t Tool) runFixDiff(rc *lintRunCtx, out, errOut io.Writer) error {
	po, err := t.runPass(rc, true, false, true, false, passScope{}, errOut)
	if err != nil {
		return err
	}
	if len(po.res.Errors) > 0 || po.analyzerErrors > 0 || len(po.typedErrs) > 0 {
		return lintVerdict(po.res, verdictInput{
			logged:         len(po.logged) + rc.setupErrors,
			failing:        countErrors(po.res.Findings, rc.deleg),
			analyzerErrors: po.analyzerErrors,
			typedErrors:    len(po.typedErrs),
			maxWarnings:    rc.maxWarnings,
			deleg:          rc.deleg,
		}, errOut)
	}
	fixes := collectFixes(po.trackedFixes)
	rep, err := fixapply.Apply(fixapply.Input{
		Fixes:         fixes,
		PkgNames:      po.typedOut.PkgNames,
		FileHashes:    po.typedOut.FileHashes,
		GeneratedMode: rc.generated,
		Diff:          true,
		ErrOut:        errOut,
	})
	if err != nil {
		return err
	}
	fmtFlagged := formatterFlaggedFiles(po.res.Findings, formatterNames(rc.deleg))
	_, fmtDiff, err := t.runFormatFix(rc, fmtFlagged, true)
	if err != nil {
		return err
	}
	if rc.deleg != nil && len(rc.deleg.linters) > 0 {
		fmt.Fprintf(errOut, "vxlint: -diff dry-run is not supported for delegated linters (%s); skipping delegated fixes\n", strings.Join(rc.deleg.linters, ", "))
	}
	combined := combineDiffs(rep.Diff, fmtDiff)
	if len(combined) > 0 {
		if _, err := out.Write(combined); err != nil {
			return err
		}
		return findingsFor(rc.deleg)
	}
	return nil
}

func (t Tool) runFixWrite(rc *lintRunCtx, maxPasses int, out, errOut io.Writer) error {
	if len(rc.analyzers) > 0 {
		sess, closeSess, err := t.openTypedSession(rc.place, errOut)
		if err != nil {
			return err
		}
		rc.typedSession = sess
		defer func() {
			rc.typedSession = nil
			closeSess()
		}()
	}

	var tracker cycleTracker
	var lastPass passOutcome
	var prevPass passOutcome
	var havePrev bool
	var nextScope passScope
	var haveCleanFinal bool
	hasDeleg := rc.deleg != nil && len(rc.deleg.linters) > 0
	fmtNames := formatterNames(rc.deleg)
	canFmtFix := t.FormatFixFiles != nil || (t.FormatFix != nil && rc.deleg != nil && len(fmtNames) > 0)

	for pass := 1; pass <= maxPasses; pass++ {
		var passErr syncBuffer
		po, err := t.runPass(rc, true, false, pass == 1, false, nextScope, &passErr)
		if err != nil {
			_, _ = passErr.WriteTo(errOut)
			return err
		}
		if len(po.res.Errors) > 0 || po.analyzerErrors > 0 || len(po.typedErrs) > 0 {
			_, _ = passErr.WriteTo(errOut)
			return t.finishLint(rc, po, out, errOut)
		}
		if havePrev && nextScope.scoped() {
			po = mergePassOutcome(prevPass, po, nextScope, len(rc.analyzers) > 0)
		}
		prevPass = po
		havePrev = true
		fixes := collectFixes(po.trackedFixes)
		var fmtFlagged []string
		if pass == 1 {
			fmtFlagged = formatterFlaggedFiles(po.res.Findings, fmtNames)
		}
		tracker.seed(po.typedOut.FileHashes, fixes)
		tracker.seedFiles(po.typedOut.FileHashes, fmtFlagged)
		canCleanFinal := !hasDeleg && (len(fmtNames) == 0 || (t.Format != nil && (pass == 1 || canFmtFix)))
		var beforeBytes map[string][]byte
		if canCleanFinal && len(rc.analyzers) > 0 && len(fmtFlagged) == 0 && len(fixes) > 0 {
			beforeBytes = captureFixBaselines(fixes)
		}
		rep, err := fixapply.Apply(fixapply.Input{
			Fixes:         fixes,
			PkgNames:      po.typedOut.PkgNames,
			FileHashes:    po.typedOut.FileHashes,
			GeneratedMode: rc.generated,
			Diff:          false,
			ErrOut:        errOut,
		})
		if err != nil {
			_, _ = passErr.WriteTo(errOut)
			return err
		}
		fmtTargets := mergeUniqueSorted(rep.Changed, fmtFlagged)
		fmtChanged, _, err := t.runFormatFix(rc, fmtTargets, false)
		if err != nil {
			_, _ = passErr.WriteTo(errOut)
			return err
		}
		changed := mergeUniqueSorted(rep.Changed, fmtChanged)
		if len(changed) == 0 {
			if canCleanFinal {
				_, _ = passErr.WriteTo(errOut)
				lastPass = po
				haveCleanFinal = true
			}
			break
		}
		if beforeBytes != nil && rep.SkippedConflicts == 0 && rep.SkippedGenerated == 0 && len(fmtChanged) == 0 && allCommentOnlyEdits(changed, beforeBytes) {
			if converged, ok := t.convergeCommentOnly(rc, po, changed); ok {
				_, _ = passErr.WriteTo(errOut)
				lastPass = converged
				haveCleanFinal = true
				break
			}
		}
		if cycleFile, cycled := tracker.recordAndCheck(changed); cycled {
			fmt.Fprintf(errOut, "vxlint: fix cycle detected on %s; stopping after pass %d\n", cycleFile, pass)
			break
		}
		nextScope = scopedPassFor(rc, changed)
	}

	if hasDeleg {
		haveCleanFinal = false
		if err := runDelegateFix(context.Background(), rc.deleg, rc.root, errOut); err != nil {
			return err
		}
	}
	if !haveCleanFinal {
		po, err := t.runPass(rc, false, true, true, false, passScope{}, errOut)
		if err != nil {
			return err
		}
		lastPass = po
	}
	return t.finishLint(rc, lastPass, out, errOut)
}

type passScope struct {
	syntaxFiles   []string
	syntaxFileSet map[string]bool
	typedPatterns []string
	typedDirs     []string
	typedDirSet   map[string]bool
}

func (ps passScope) scoped() bool {
	return len(ps.syntaxFileSet) > 0 || len(ps.typedDirSet) > 0
}

func canonicalPath(p string) string {
	c := cleanAbs(p)
	if c == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(c); err == nil {
		return resolved
	}
	return c
}

func stringSet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, s := range items {
		set[s] = true
	}
	return set
}

func scopedPassFor(rc *lintRunCtx, changed []string) passScope {
	if len(changed) == 0 {
		return passScope{}
	}
	absRoot := canonicalPath(rc.root)
	if absRoot == "" {
		return passScope{}
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		return passScope{}
	}
	changedFiles := make([]string, 0, len(changed))
	for _, f := range changed {
		if c := canonicalPath(f); c != "" {
			changedFiles = append(changedFiles, c)
		}
	}
	slices.Sort(changedFiles)
	changedFiles = slices.Compact(changedFiles)
	if len(changedFiles) == 0 {
		return passScope{}
	}
	if len(rc.analyzers) == 0 {
		return passScope{
			syntaxFiles:   changedFiles,
			syntaxFileSet: stringSet(changedFiles),
		}
	}
	if patterns, dirs, ok := scopedMainPatterns(absRoot, changedFiles); ok {
		syntaxFiles := dirGoFiles(dirs)
		if len(syntaxFiles) == 0 {
			return passScope{}
		}
		return passScope{
			syntaxFiles:   syntaxFiles,
			syntaxFileSet: stringSet(syntaxFiles),
			typedPatterns: patterns,
			typedDirs:     dirs,
			typedDirSet:   stringSet(dirs),
		}
	}
	if judging(rc.cfg) && !rc.ignoreNolint {
		return passScope{}
	}
	return passScope{
		syntaxFiles:   changedFiles,
		syntaxFileSet: stringSet(changedFiles),
	}
}

func scopedMainPatterns(absRoot string, changedFiles []string) (patterns, dirs []string, ok bool) {
	seenDir := make(map[string]bool, len(changedFiles))
	seenPat := make(map[string]bool, len(changedFiles))
	fset := token.NewFileSet()
	for _, f := range changedFiles {
		if !strings.HasSuffix(f, ".go") {
			return nil, nil, false
		}
		dir := filepath.Dir(f)
		relDir, err := filepath.Rel(absRoot, dir)
		if err != nil || relDir == ".." || strings.HasPrefix(relDir, ".."+string(filepath.Separator)) {
			return nil, nil, false
		}
		af, err := parser.ParseFile(fset, f, nil, parser.PackageClauseOnly)
		if err != nil || af == nil || af.Name == nil {
			return nil, nil, false
		}
		if af.Name.Name != "main" && af.Name.Name != "main_test" {
			return nil, nil, false
		}
		if !seenDir[dir] {
			seenDir[dir] = true
			dirs = append(dirs, dir)
		}
		pat := "."
		if relDir != "." {
			pat = "./" + filepath.ToSlash(relDir)
		}
		if !seenPat[pat] {
			seenPat[pat] = true
			patterns = append(patterns, pat)
		}
	}
	if len(patterns) == 0 {
		return nil, nil, false
	}
	slices.Sort(patterns)
	slices.Sort(dirs)
	return patterns, dirs, true
}

func dirGoFiles(dirs []string) []string {
	var out []string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		for _, d := range entries {
			if d.IsDir() {
				continue
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			p := filepath.Join(dir, name)
			if d.Type()&fs.ModeSymlink != 0 {
				if info, err := os.Stat(p); err == nil && info.IsDir() {
					continue
				}
			}
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func scopedFeed(root, cwd string, files []string, excluded, kept func(string) bool, found *int) func(emit func(string)) {
	baseCwd := canonicalPath(cwd)
	return func(emit func(string)) {
		for _, f := range files {
			p := display(root, baseCwd, f)
			*found++
			if !excluded(p) && kept(p) {
				emit(p)
			}
		}
	}
}

func mergePassOutcome(prev, cur passOutcome, ps passScope, hasTyped bool) passOutcome {
	merged := cur
	merged.res.Files = prev.res.Files
	merged.res.Excluded = prev.res.Excluded
	merged.res.Bytes = prev.res.Bytes
	if len(ps.typedDirSet) > 0 {
		merged.res.Findings = mergeDirFindings(prev.res.Findings, cur.res.Findings, ps.typedDirSet)
		merged.syntaxFindings = mergeDirFindings(prev.syntaxFindings, cur.syntaxFindings, ps.typedDirSet)
		return merged
	}
	if len(ps.syntaxFileSet) > 0 {
		if !hasTyped {
			merged.res.Findings = mergeFileFindings(prev.res.Findings, cur.res.Findings, ps.syntaxFileSet)
		} else {
			merged.res.Findings = mergeFileFindings(prev.syntaxFindings, cur.res.Findings, ps.syntaxFileSet)
		}
		merged.syntaxFindings = mergeFileFindings(prev.syntaxFindings, cur.syntaxFindings, ps.syntaxFileSet)
		return merged
	}
	return cur
}

func mergeDirFindings(prev, cur []port.Finding, replacedDirs map[string]bool) []port.Finding {
	out := make([]port.Finding, 0, len(prev)+len(cur))
	cache := make(map[string]bool)
	for _, f := range prev {
		name := f.Pos.Filename
		replaced := false
		if name != "" {
			var ok bool
			replaced, ok = cache[name]
			if !ok {
				replaced = replacedDirs[filepath.Dir(canonicalPath(name))]
				cache[name] = replaced
			}
		}
		if !replaced {
			out = append(out, f)
		}
	}
	out = append(out, cur...)
	port.SortFindings(out)
	return out
}

func mergeFileFindings(prev, cur []port.Finding, replacedFiles map[string]bool) []port.Finding {
	out := make([]port.Finding, 0, len(prev)+len(cur))
	cache := make(map[string]bool)
	for _, f := range prev {
		name := f.Pos.Filename
		replaced := false
		if name != "" {
			var ok bool
			replaced, ok = cache[name]
			if !ok {
				replaced = replacedFiles[canonicalPath(name)]
				cache[name] = replaced
			}
		}
		if !replaced {
			out = append(out, f)
		}
	}
	out = append(out, cur...)
	port.SortFindings(out)
	return out
}
