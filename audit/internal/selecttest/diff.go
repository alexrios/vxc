package selecttest

import (
	"bufio"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type lineRange struct {
	Start int
	End   int
}

type gitDiff struct {
	names []string
	lines map[string][]lineRange
}

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+\d+(?:,\d+)? @@`)

func gitChanges(ctx context.Context, dir, since string) (gitDiff, error) {
	names, err := gitLines(ctx, dir, "diff", "--name-only", "--no-renames", "--relative", since, "--")
	if err != nil {
		return gitDiff{}, err
	}
	patch, err := run(ctx, dir, "git", "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--relative", since, "--")
	if err != nil {
		return gitDiff{}, err
	}
	untracked, err := gitLines(ctx, dir, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return gitDiff{}, err
	}
	all := append(names, untracked...)
	slices.Sort(all)
	return gitDiff{names: slices.Compact(all), lines: parseHunks(string(patch))}, nil
}

func gitLines(ctx context.Context, dir string, args ...string) ([]string, error) {
	out, err := run(ctx, dir, "git", args...)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func resolve(ctx context.Context, dir, ref string) (string, error) {
	out, err := run(ctx, dir, "git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func parseHunks(patch string) map[string][]lineRange {
	changes := map[string][]lineRange{}
	sc := bufio.NewScanner(strings.NewReader(patch))
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	file, inHeader := "", false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "diff "):
			file, inHeader = "", true
		case inHeader && strings.HasPrefix(line, "+++ "):
			file = diffPath(strings.TrimPrefix(line, "+++ "))
		case strings.HasPrefix(line, "@@ "):
			inHeader = false
			if r, ok := hunkRange(line); ok && file != "" {
				changes[file] = append(changes[file], r)
			}
		}
	}
	return changes
}

func hunkRange(line string) (lineRange, bool) {
	m := hunkHeader.FindStringSubmatch(line)
	if m == nil {
		return lineRange{}, false
	}
	start, _ := strconv.Atoi(m[1])
	count := 1
	if m[2] != "" {
		count, _ = strconv.Atoi(m[2])
	}
	if count == 0 {
		return lineRange{Start: start, End: start + 1}, true
	}
	return lineRange{Start: start, End: start + count - 1}, true
}

func diffPath(raw string) string {
	raw, _, _ = strings.Cut(raw, "\t")
	raw = strings.Trim(raw, `"`)
	if raw == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(raw, "b/")
}
