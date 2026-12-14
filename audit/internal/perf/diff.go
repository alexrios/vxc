package perf

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	diffContext = 3
	lcsLimit    = 4_000_000
)

type diffOp struct {
	kind byte
	text string
}

func splitLines(s string) []string {
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func unifiedDiff(rel, oldS, newS string) string {
	if oldS == newS || !strings.HasSuffix(oldS, "\n") || !strings.HasSuffix(newS, "\n") {
		return ""
	}
	ops := diffOps(splitLines(oldS), splitLines(newS))
	hunks := buildHunks(ops)
	if len(hunks) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", rel, rel)
	for _, h := range hunks {
		b.WriteString(h)
	}
	return b.String()
}

func diffOps(a, b []string) []diffOp {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var ops []diffOp
	for _, l := range a[:pre] {
		ops = append(ops, diffOp{' ', l})
	}
	ops = append(ops, middleOps(a[pre:len(a)-suf], b[pre:len(b)-suf])...)
	for _, l := range a[len(a)-suf:] {
		ops = append(ops, diffOp{' ', l})
	}
	return ops
}

func middleOps(a, b []string) []diffOp {
	var ops []diffOp
	if len(a)*len(b) > lcsLimit {
		for _, l := range a {
			ops = append(ops, diffOp{'-', l})
		}
		for _, l := range b {
			ops = append(ops, diffOp{'+', l})
		}
		return ops
	}
	n, m := len(a), len(b)
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			ops = append(ops, diffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{'-', a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{'+', b[j]})
	}
	return ops
}

func buildHunks(ops []diffOp) []string {
	var changed []int
	for i, o := range ops {
		if o.kind != ' ' {
			changed = append(changed, i)
		}
	}
	var hunks []string
	for k := 0; k < len(changed); {
		start := max(changed[k]-diffContext, 0)
		end := changed[k]
		k++
		for k < len(changed) && changed[k]-end <= 2*diffContext+1 {
			end = changed[k]
			k++
		}
		end = min(end+diffContext, len(ops)-1)
		hunks = append(hunks, renderHunk(ops, start, end))
	}
	return hunks
}

func renderHunk(ops []diffOp, start, end int) string {
	oldStart, newStart := 1, 1
	for _, o := range ops[:start] {
		if o.kind != '+' {
			oldStart++
		}
		if o.kind != '-' {
			newStart++
		}
	}
	var body strings.Builder
	oldCount, newCount := 0, 0
	for _, o := range ops[start : end+1] {
		body.WriteByte(o.kind)
		body.WriteString(o.text)
		body.WriteByte('\n')
		if o.kind != '+' {
			oldCount++
		}
		if o.kind != '-' {
			newCount++
		}
	}
	if oldCount == 0 {
		oldStart--
	}
	if newCount == 0 {
		newStart--
	}
	return fmt.Sprintf("@@ -%d,%d +%d,%d @@\n%s", oldStart, oldCount, newStart, newCount, body.String())
}

func applyPatch(src, patch string) (string, error) {
	old := splitLines(src)
	lines := strings.Split(patch, "\n")
	var out []string
	pos := 0
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "@@ ") {
			continue
		}
		start, oc, nc, err := parseHunkHeader(lines[i])
		if err != nil {
			return "", err
		}
		if oc == 0 {
			start++
		}
		if start-1 < pos || start-1 > len(old) {
			return "", fmt.Errorf("patch: hunk at line %d out of order", start)
		}
		out = append(out, old[pos:start-1]...)
		pos = start - 1
		for seenOld, seenNew := 0, 0; seenOld < oc || seenNew < nc; {
			i++
			if i >= len(lines) || lines[i] == "" {
				return "", fmt.Errorf("patch: hunk at line %d is truncated", start)
			}
			text := lines[i][1:]
			switch lines[i][0] {
			case ' ', '-':
				if pos >= len(old) || old[pos] != text {
					return "", fmt.Errorf("patch: line %d does not match the file", pos+1)
				}
				pos++
				seenOld++
				if lines[i][0] == ' ' {
					out = append(out, text)
					seenNew++
				}
			case '+':
				out = append(out, text)
				seenNew++
			default:
				return "", fmt.Errorf("patch: bad line %q", lines[i])
			}
		}
	}
	out = append(out, old[pos:]...)
	return strings.Join(out, "\n") + "\n", nil
}

func parseHunkHeader(h string) (start, oc, nc int, err error) {
	var oldPart, newPart string
	if _, err = fmt.Sscanf(h, "@@ %s %s @@", &oldPart, &newPart); err != nil {
		return 0, 0, 0, fmt.Errorf("patch: header %q: %w", h, err)
	}
	start, oc, err = parseRange(strings.TrimPrefix(oldPart, "-"))
	if err != nil {
		return 0, 0, 0, err
	}
	_, nc, err = parseRange(strings.TrimPrefix(newPart, "+"))
	return start, oc, nc, err
}

func parseRange(s string) (int, int, error) {
	a, b, ok := strings.Cut(s, ",")
	start, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, fmt.Errorf("patch: range %q: %w", s, err)
	}
	if !ok {
		return start, 1, nil
	}
	count, err := strconv.Atoi(b)
	if err != nil {
		return 0, 0, fmt.Errorf("patch: range %q: %w", s, err)
	}
	return start, count, nil
}
