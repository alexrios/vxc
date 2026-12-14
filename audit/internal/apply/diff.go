package apply

import (
	"fmt"
	"strings"
)

const diffContext = 3

// Unified renders the change from oldS to newS as one unified-diff hunk with three lines of context, or "" when nothing changed.
func Unified(rel, oldS, newS string) string {
	a, b := splitLines(oldS), splitLines(newS)
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	if pre == len(a) && pre == len(b) {
		return ""
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	before := max(0, pre-diffContext)
	after := min(suf, diffContext)
	oldEnd, newEnd := len(a)-suf+after, len(b)-suf+after
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- a/%s\n+++ b/%s\n", rel, rel)
	fmt.Fprintf(&sb, "@@ -%s +%s @@\n", hunkRange(before, oldEnd-before), hunkRange(before, newEnd-before))
	writeLines(&sb, " ", a[before:pre])
	writeLines(&sb, "-", a[pre:len(a)-suf])
	writeLines(&sb, "+", b[pre:len(b)-suf])
	writeLines(&sb, " ", a[len(a)-suf:oldEnd])
	return sb.String()
}

func splitLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

func writeLines(sb *strings.Builder, prefix string, lines []string) {
	for _, l := range lines {
		sb.WriteString(prefix + l)
		if !strings.HasSuffix(l, "\n") {
			sb.WriteString("\n")
		}
	}
}

func hunkRange(before, count int) string {
	start := before + 1
	if count == 0 {
		start = before
	}
	return fmt.Sprintf("%d,%d", start, count)
}
