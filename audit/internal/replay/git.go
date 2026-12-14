package replay

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const messagePattern = "fix|bug|regress|panic|race|crash"

type repo struct {
	dir    string
	top    string
	prefix string
}

type change struct {
	Path   string
	Status string
}

type candidate struct {
	SHA     string
	Subject string
	Changes []change
}

type lineRange struct {
	Start int
	End   int
}

var hunkNew = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func openRepo(ctx context.Context, dir string) (repo, error) {
	top, err := gitOut(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return repo{}, fmt.Errorf("open repository %s: %w", dir, err)
	}
	prefix, err := gitOut(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return repo{}, fmt.Errorf("open repository %s: %w", dir, err)
	}
	return repo{dir: dir, top: top, prefix: strings.Trim(prefix, "/")}, nil
}

func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...)
	out, err := exec.CommandContext(ctx, "git", full...).Output()
	if err != nil {
		return "", gitError(args, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func gitError(args []string, err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(ee.Stderr)))
	}
	return fmt.Errorf("git %s: %w", args[0], err)
}

func listCandidates(ctx context.Context, r repo, limit int) ([]candidate, error) {
	out, err := gitOut(ctx, r.dir, "log", "--no-merges", "-i", "-E", "--grep="+messagePattern, "--format=%H%x1f%P%x1f%s")
	if err != nil {
		return nil, err
	}
	var cands []candidate
	for _, line := range strings.Split(out, "\n") {
		if len(cands) == limit {
			break
		}
		f := strings.SplitN(line, "\x1f", 3)
		if len(f) != 3 || f[1] == "" {
			continue
		}
		changes, err := commitChanges(ctx, r, f[0])
		if err != nil {
			return nil, err
		}
		if qualifies(changes) {
			cands = append(cands, candidate{SHA: f[0], Subject: f[2], Changes: changes})
		}
	}
	return cands, nil
}

func commitChanges(ctx context.Context, r repo, sha string) ([]change, error) {
	out, err := gitOut(ctx, r.dir, "diff-tree", "-r", "--no-commit-id", "--no-renames", "--name-status", sha)
	if err != nil {
		return nil, err
	}
	var changes []change
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) == 2 {
			changes = append(changes, change{Path: f[1], Status: f[0]})
		}
	}
	return changes, nil
}

func qualifies(changes []change) bool {
	code, test := false, false
	for _, ch := range changes {
		switch {
		case isTestFile(ch.Path):
			test = true
		case strings.HasSuffix(ch.Path, ".go"):
			code = true
		}
	}
	return code && test
}

func isTestFile(p string) bool {
	return strings.HasSuffix(p, "_test.go")
}

func goFiles(changes []change) []string {
	var out []string
	for _, ch := range changes {
		if strings.HasSuffix(ch.Path, ".go") {
			out = append(out, ch.Path)
		}
	}
	return out
}

func addWorktree(ctx context.Context, r repo, dst, sha string) error {
	_, err := gitOut(ctx, r.dir, "worktree", "add", "--detach", dst, sha)
	return err
}

func removeWorktree(ctx context.Context, r repo, dst string) error {
	_, err := gitOut(ctx, r.dir, "worktree", "remove", "--force", dst)
	rmErr := os.RemoveAll(dst)
	_, pruneErr := gitOut(ctx, r.dir, "worktree", "prune")
	return errors.Join(err, rmErr, pruneErr)
}

func setState(ctx context.Context, wt, rev string, paths []string) error {
	for _, p := range paths {
		if _, err := gitOut(ctx, wt, "cat-file", "-e", rev+":"+p); err == nil {
			if _, err := gitOut(ctx, wt, "checkout", rev, "--", p); err != nil {
				return err
			}
			continue
		}
		if err := os.Remove(filepath.Join(wt, filepath.FromSlash(p))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", p, err)
		}
	}
	return nil
}

func changedLines(ctx context.Context, r repo, parent, sha string, paths []string) (map[string][]lineRange, error) {
	if len(paths) == 0 {
		return map[string][]lineRange{}, nil
	}
	args := append([]string{"diff", "--unified=0", "--no-renames", "--no-color", "--no-ext-diff", parent, sha, "--"}, paths...)
	out, err := gitOut(ctx, r.dir, args...)
	if err != nil {
		return nil, err
	}
	return parseNewRanges(out), nil
}

func parseNewRanges(patch string) map[string][]lineRange {
	out := map[string][]lineRange{}
	file := ""
	for _, line := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(line, "+++ "), "b/")
			if file == "/dev/null" {
				file = ""
			}
		case strings.HasPrefix(line, "@@ "):
			m := hunkNew.FindStringSubmatch(line)
			if m == nil || file == "" {
				continue
			}
			start, _ := strconv.Atoi(m[1])
			count := 1
			if m[2] != "" {
				count, _ = strconv.Atoi(m[2])
			}
			if count > 0 {
				out[file] = append(out[file], lineRange{Start: start, End: start + count - 1})
			}
		}
	}
	return out
}

func inModule(prefix, p string) (string, bool) {
	if prefix == "" {
		return p, true
	}
	if p == prefix {
		return ".", true
	}
	return strings.CutPrefix(p, prefix+"/")
}

func packagePattern(rel string) string {
	if rel == "." {
		return "."
	}
	return "./" + path.Clean(rel)
}
