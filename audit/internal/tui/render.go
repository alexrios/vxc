package tui

import (
	"fmt"
	"strings"
)

const keysHelp = "j/k move  tab kind  / filter  y copy prompt  q quit"

// Render draws s as plain lines no wider than width runes, at most height lines; it holds no escape codes.
func Render(s State, width, height int) []string {
	if width < 1 || height < 1 {
		return nil
	}
	top := topLines(s, width)
	footer := fit(footerText(s), width)
	body := max(height-len(top)-1, 0)
	listRows := body / 2
	lines := append(top, listPane(s, listRows, width)...)
	lines = append(lines, detailPane(s, body-listRows, width)...)
	lines = append(lines, footer)
	return lines[:min(len(lines), height)]
}

func topLines(s State, width int) []string {
	lines := []string{fit(s.Header, width), fit(tabLine(s), width)}
	if s.Editing || s.Filter != "" {
		mark := ""
		if s.Editing {
			mark = "_"
		}
		lines = append(lines, fit("filter: "+s.Filter+mark, width))
	}
	return lines
}

func tabLine(s State) string {
	counts := [kindCount]int{}
	for _, it := range s.All {
		counts[it.Kind]++
	}
	tabs := make([]string, 0, kindCount)
	for k := range kindCount {
		label := fmt.Sprintf("%s %d", k, counts[k])
		if k == s.Kind {
			label = "[" + label + "]"
		} else {
			label = " " + label + " "
		}
		tabs = append(tabs, label)
	}
	return strings.Join(tabs, " ")
}

func footerText(s State) string {
	if s.Editing {
		return "type to filter  enter done  esc clear"
	}
	if s.Notice != "" {
		return s.Notice + "  |  " + keysHelp
	}
	return keysHelp
}

func listPane(s State, rows, width int) []string {
	if rows < 1 {
		return nil
	}
	vis := s.Visible()
	if len(vis) == 0 {
		return []string{fit("  no items", width)}
	}
	cur := clampCursor(s.Cursor, len(vis))
	start := max(0, cur-rows+1)
	end := min(len(vis), start+rows)
	lines := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		mark := "  "
		if i == cur {
			mark = "> "
		}
		lines = append(lines, fit(mark+listLine(vis[i]), width))
	}
	return lines
}

func listLine(it Item) string {
	line := it.Title + "  " + it.Location
	if it.GainMS > 0 {
		line += fmt.Sprintf("  saves %d ms", it.GainMS)
	}
	return line
}

func detailPane(s State, rows, width int) []string {
	if rows < 1 {
		return nil
	}
	it, ok := s.Selected()
	if !ok {
		return []string{fit("nothing to show", width)}
	}
	src := []string{it.Title, it.Location, "", it.Message}
	if it.Evidence != "" {
		src = append(src, "evidence: "+it.Evidence)
	}
	if it.Prompt != "" {
		src = append(src, "fix: "+it.Prompt)
	}
	if it.Patch != "" {
		src = append(src, "patch:")
		src = append(src, strings.Split(it.Patch, "\n")...)
	}
	var lines []string
	for _, l := range src {
		lines = append(lines, wrapLine(l, width)...)
	}
	return lines[:min(len(lines), rows)]
}

func wrapLine(s string, width int) []string {
	rs := []rune(clean(s))
	if len(rs) == 0 {
		return []string{""}
	}
	var out []string
	for len(rs) > width {
		out = append(out, string(rs[:width]))
		rs = rs[width:]
	}
	return append(out, string(rs))
}

func fit(s string, width int) string {
	rs := []rune(clean(s))
	switch {
	case len(rs) <= width:
		return string(rs)
	case width > 3:
		return string(rs[:width-3]) + "..."
	}
	return string(rs[:width])
}

func clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("    ")
		case r < 0x20 || r == 0x7f:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
