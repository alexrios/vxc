package compat

import (
	"bufio"
	"bytes"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Changes maps a file to the new-side line ranges a diff touched; a nil range list marks a whole new file.
type Changes map[string][]LineRange

// LineRange is an inclusive span of lines.
type LineRange struct{ From, To int }

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// ParseUnifiedDiff reads the added and changed lines of every file in a unified diff.
func ParseUnifiedDiff(out []byte) Changes {
	changes := Changes{}
	var file string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "+++ "):
			name := strings.TrimPrefix(line, "+++ ")
			name, _, _ = strings.Cut(name, "\t")
			if name == "/dev/null" {
				file = ""
				continue
			}
			file = filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(name, "b/"), "./"))
			if _, ok := changes[file]; !ok {
				changes[file] = []LineRange{}
			}
		case file != "" && strings.HasPrefix(line, "@@"):
			m := hunkHeader.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			from, _ := strconv.Atoi(m[1])
			count := 1
			if m[2] != "" {
				count, _ = strconv.Atoi(m[2])
			}
			if count > 0 {
				changes[file] = append(changes[file], LineRange{from, from + count - 1})
			}
		}
	}
	return changes
}

// Touches reports whether line of file was added or changed.
func (c Changes) Touches(file string, line int) bool {
	ranges, ok := c[filepath.ToSlash(file)]
	if !ok {
		return false
	}
	if ranges == nil {
		return true
	}
	for _, r := range ranges {
		if line >= r.From && line <= r.To {
			return true
		}
	}
	return false
}

// GoFiles lists the changed files that are Go sources.
func (c Changes) GoFiles() []string {
	var out []string
	for f := range c {
		if strings.HasSuffix(f, ".go") {
			out = append(out, f)
		}
	}
	return out
}

// AddNewFiles marks files git does not track yet as changed in full.
func (c Changes) AddNewFiles(files []string) {
	for _, f := range files {
		c[filepath.ToSlash(f)] = nil
	}
}
