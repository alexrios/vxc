// Package history finds the regression tests that fix commits added or changed, so that pruning keeps them.
// A fix commit names a behaviour fix or is shaped like one; root commits and sweeps of many tests pin nothing.
package history

import (
	"context"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Pin is the newest fix commit that added or changed a test, with its subject line.
type Pin struct {
	Commit  string
	Subject string
}

const (
	commitMark     = "@@@"
	maxShapeSource = 60
	maxShapeTests  = 2
	maxShapeHits   = 4
	maxFixHits     = 12
)

var (
	fixSubject   = regexp.MustCompile(`(?i)\b(fix|fixes|fixed|fixing|bug|bugfix|regression|panic|panics|crash|race|deadlock)\b`)
	strongFix    = regexp.MustCompile(`(?i)\b(bug|bugfix|regression|panics?|crash|crashes|race|deadlocks?)\b`)
	notBehaviour = regexp.MustCompile(`(?i)\b(typos?|lint|linter|docs?|documentation|comments?|readme|ci|flaky|vet|format|formatting|style|spelling|changelog|deps?|dependencies|bump)\b`)
	hunkTest     = regexp.MustCompile(`^@@ .* @@ func ((?:Test|Fuzz|Example)\w*)\(`)
	addedTest    = regexp.MustCompile(`^\+func ((?:Test|Fuzz|Example)\w*)\(`)
)

type fileStat struct {
	path    string
	added   int
	deleted int
}

type logEntry struct {
	sha     string
	subject string
	root    bool
	files   []fileStat
}

type fixKind int

const (
	bySubject fixKind = iota + 1
	byShape
)

type hit struct {
	commit  string
	subject string
	file    string
	name    string
	added   bool
}

// Key is the map key of a test: its package directory relative to the repository root, a NUL byte and the test name.
func Key(pkgDir, name string) string {
	return pkgDir + "\x00" + name
}

// Top returns the top directory of the git repository that holds dir, and an error when there is none or git is missing.
func Top(ctx context.Context, dir string) (string, error) {
	out, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("git top of %s: %w", dir, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Pinned maps every test that the last maxCommits fix commits of repoRoot added or changed to its newest such commit.
// Outside a git repository, without git or before the first commit, it returns an empty map.
func Pinned(ctx context.Context, repoRoot string, maxCommits int) (map[string]Pin, error) {
	pins := map[string]Pin{}
	if _, err := Top(ctx, repoRoot); err != nil {
		return pins, nil
	}
	if _, err := git(ctx, repoRoot, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		return pins, nil
	}
	n := strconv.Itoa(maxCommits)
	names, err := git(ctx, repoRoot, "log", "-n", n, "--no-merges", "--format=%H%x00%P%x00%s", "--numstat")
	if err != nil {
		return nil, fmt.Errorf("git log for pinned tests: %w", err)
	}
	selected := selectFixes(parseLog(string(names)))
	if len(selected) == 0 {
		return pins, nil
	}
	diff, err := git(ctx, repoRoot, "log", "-n", n, "--no-merges", "-p", "-U0", "--no-ext-diff", "--format="+commitMark+"%H%x00%s", "--", "*_test.go")
	if err != nil {
		return nil, fmt.Errorf("git log -p for pinned tests: %w", err)
	}
	for _, h := range admitted(parseHunks(string(diff)), selected) {
		key := Key(path.Dir(h.file), h.name)
		if _, ok := pins[key]; !ok {
			pins[key] = Pin{Commit: h.commit, Subject: h.subject}
		}
	}
	return pins, nil
}

func admitted(hits []hit, selected map[string]fixKind) []hit {
	byCommit := map[string][]hit{}
	var order []string
	for _, h := range hits {
		if selected[h.commit] == 0 {
			continue
		}
		if _, ok := byCommit[h.commit]; !ok {
			order = append(order, h.commit)
		}
		byCommit[h.commit] = append(byCommit[h.commit], h)
	}
	var out []hit
	for _, sha := range order {
		if sweep := len(byCommit[sha]) > maxFixHits; !sweep && (selected[sha] == bySubject || regressionShaped(byCommit[sha])) {
			out = append(out, byCommit[sha]...)
		}
	}
	return out
}

func regressionShaped(hits []hit) bool {
	added := 0
	for _, h := range hits {
		if h.added {
			added++
		}
	}
	return added >= 1 && added <= maxShapeTests && len(hits) <= maxShapeHits
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	full := append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...)
	return exec.CommandContext(ctx, "git", full...).Output()
}

func parseLog(text string) []logEntry {
	var out []logEntry
	for _, line := range strings.Split(text, "\n") {
		if head := strings.SplitN(line, "\x00", 3); len(head) == 3 {
			out = append(out, logEntry{sha: head[0], root: strings.TrimSpace(head[1]) == "", subject: head[2]})
			continue
		}
		if len(out) > 0 {
			if st, ok := parseStat(line); ok {
				last := &out[len(out)-1]
				last.files = append(last.files, st)
			}
		}
	}
	return out
}

func parseStat(line string) (fileStat, bool) {
	cols := strings.SplitN(line, "\t", 3)
	if len(cols) != 3 {
		return fileStat{}, false
	}
	added, _ := strconv.Atoi(cols[0])
	deleted, _ := strconv.Atoi(cols[1])
	return fileStat{path: cols[2], added: added, deleted: deleted}, true
}

func selectFixes(entries []logEntry) map[string]fixKind {
	out := map[string]fixKind{}
	for _, e := range entries {
		if e.root || !hasFile(e.files, isTest) || !hasFile(e.files, isSource) {
			continue
		}
		switch {
		case isBehaviourFix(e.subject):
			out[e.sha] = bySubject
		case editsSource(e.files):
			out[e.sha] = byShape
		}
	}
	return out
}

func editsSource(files []fileStat) bool {
	deleted, changed := 0, 0
	for _, f := range files {
		if isSource(f.path) {
			deleted += f.deleted
			changed += f.added + f.deleted
		}
	}
	return deleted > 0 && changed <= maxShapeSource
}

func isBehaviourFix(subject string) bool {
	return strongFix.MatchString(subject) || (fixSubject.MatchString(subject) && !notBehaviour.MatchString(subject))
}

func hasFile(files []fileStat, pred func(string) bool) bool {
	return slices.ContainsFunc(files, func(f fileStat) bool { return pred(f.path) })
}

func isTest(file string) bool {
	return strings.HasSuffix(file, "_test.go")
}

func isSource(file string) bool {
	return strings.HasSuffix(file, ".go") && !isTest(file)
}

type hunkState struct {
	ctx      string
	removed  bool
	declHead bool
	added    bool
}

func (h *hunkState) note(line string) {
	switch {
	case strings.HasPrefix(line, "-"):
		h.removed = true
	case strings.HasPrefix(line, "+") && !h.added && strings.TrimSpace(line[1:]) != "":
		h.added = true
		h.declHead = strings.HasPrefix(line, "+func ")
	}
}

func (h hunkState) changesInside() bool {
	return h.ctx != "" && (h.removed || !h.declHead)
}

func parseHunks(text string) []hit {
	var out []hit
	var cur hit
	var h hunkState
	flush := func() {
		if h.changesInside() {
			out = append(out, cur.named(h.ctx))
		}
		h = hunkState{}
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, commitMark):
			flush()
			sha, subject, _ := strings.Cut(line[len(commitMark):], "\x00")
			cur = hit{commit: sha, subject: subject}
		case strings.HasPrefix(line, "diff --git"):
			flush()
		case strings.HasPrefix(line, "+++ b/"):
			cur.file = strings.TrimPrefix(line, "+++ b/")
		case strings.HasPrefix(line, "@@ "):
			flush()
			if m := hunkTest.FindStringSubmatch(line); m != nil {
				h.ctx = m[1]
			}
		case strings.HasPrefix(line, "+"), strings.HasPrefix(line, "-"), strings.HasPrefix(line, " "):
			h.note(line)
			if m := addedTest.FindStringSubmatch(line); m != nil {
				out = append(out, cur.named(m[1]).asAdded())
			}
		}
	}
	flush()
	return out
}

func (h hit) asAdded() hit {
	h.added = true
	return h
}

func (h hit) named(name string) hit {
	h.name = name
	return h
}
