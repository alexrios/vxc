package mutate

import (
	"bufio"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

type lineRange struct {
	Start int
	End   int
}

type changeSet map[string][]lineRange

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func parseDiffRanges(diff string) changeSet {
	changes := changeSet{}
	sc := bufio.NewScanner(strings.NewReader(diff))
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	file := ""
	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, "+++ "); ok {
			file = diffPath(rest)
			continue
		}
		m := hunkHeader.FindStringSubmatch(line)
		if m == nil || file == "" {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		changes[file] = append(changes[file], hunkRange(start, count))
	}
	return changes
}

func hunkRange(start, count int) lineRange {
	if count == 0 {
		return lineRange{Start: start, End: start + 1}
	}
	return lineRange{Start: start, End: start + count - 1}
}

func diffPath(raw string) string {
	raw, _, _ = strings.Cut(raw, "\t")
	raw = strings.Trim(raw, `"`)
	if raw == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(raw, "b/")
}

func gitChanges(ctx context.Context, root, since string) (changeSet, error) {
	env := childEnv(nil)
	diff := runCommand(ctx, root, env, 0, "git", "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--relative", since, "--", "*.go")
	if diff.Err != nil || diff.Failed {
		return nil, fmt.Errorf("git diff %s: %w", since, gitError(diff))
	}
	changes := parseDiffRanges(string(diff.Out))
	untracked := runCommand(ctx, root, env, 0, "git", "ls-files", "--others", "--exclude-standard", "--", "*.go")
	if untracked.Err != nil || untracked.Failed {
		return nil, fmt.Errorf("git ls-files: %w", gitError(untracked))
	}
	for _, name := range strings.Split(string(untracked.Out), "\n") {
		if name = strings.TrimSpace(name); name != "" {
			changes[filepath.ToSlash(name)] = []lineRange{{Start: 1, End: math.MaxInt}}
		}
	}
	return changes, nil
}

func gitError(res cmdResult) error {
	if res.Err != nil {
		return res.Err
	}
	return fmt.Errorf("%s", engine.FirstErrorLine(res.Out))
}

func (c changeSet) touches(file string, start, end int) bool {
	for _, r := range c[file] {
		if r.Start <= end && start <= r.End {
			return true
		}
	}
	return false
}

func (p *pkgRun) changedTestFiles() []string {
	var files []string
	for _, name := range append(append([]string(nil), p.pkg.TestGoFiles...), p.pkg.XTestGoFiles...) {
		if len(p.mod.changes[p.rel(filepath.Join(p.pkg.Dir, name))]) > 0 {
			files = append(files, name)
		}
	}
	return files
}

func (p *pkgRun) lineScope() []bool {
	scope := make([]bool, len(p.sites))
	for i, s := range p.sites {
		scope[i] = p.mod.changes.touches(p.rel(filepath.Join(p.pkg.Dir, s.File)), s.Line, s.EndLine)
	}
	return scope
}

func (p *pkgRun) testNames(files []string) (map[string]bool, error) {
	names := map[string]bool{}
	for _, name := range files {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.pkg.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && isTestName(fn.Name.Name) {
				names[fn.Name.Name] = true
			}
		}
	}
	return names, nil
}

func isTestName(name string) bool {
	return strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Example") || strings.HasPrefix(name, "Fuzz")
}

func (p *pkgRun) restrictToScope(scope []bool, testScope map[testID]bool) {
	keep := make([]bool, len(p.sites))
	for i := range p.sites {
		keep[i] = scope[i]
		for _, id := range p.covering[i] {
			keep[i] = keep[i] || testScope[id]
		}
	}
	p.filter(keep)
}

func (p *pkgRun) filter(keep []bool) {
	var sites []site
	var mutants []report.Mutant
	var covering [][]testID
	var hits []bool
	for i, k := range keep {
		if !k {
			continue
		}
		sites = append(sites, p.sites[i])
		mutants = append(mutants, p.mutants[i])
		covering = append(covering, p.covering[i])
		hits = append(hits, p.hit != nil && p.hit[i])
	}
	p.sites, p.mutants, p.covering, p.hit = sites, mutants, covering, hits
	p.result.Mutants = len(sites)
}
