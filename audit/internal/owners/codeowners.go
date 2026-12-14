// Package owners parses GitHub CODEOWNERS files and fills the owners of findings and mutants.
package owners

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Rule is one CODEOWNERS line: a compiled pattern and its owners; empty owners clear ownership.
type Rule struct {
	Pattern string
	Owners  []string
	re      *regexp.Regexp
}

// Rules is an ordered CODEOWNERS file; the last matching rule wins.
type Rules struct {
	rules []Rule
}

// Parse reads CODEOWNERS text, skipping comments, blank lines and patterns GitHub does not support.
func Parse(r io.Reader) (*Rules, error) {
	var out Rules
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		fields := splitFields(sc.Text())
		if len(fields) == 0 || unsupported(fields[0]) {
			continue
		}
		re, err := compile(fields[0])
		if err != nil {
			return nil, fmt.Errorf("owners: pattern %q: %w", fields[0], err)
		}
		out.rules = append(out.rules, Rule{Pattern: fields[0], Owners: fields[1:], re: re})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("owners: read: %w", err)
	}
	return &out, nil
}

// Rules returns the parsed rules in file order.
func (r *Rules) Rules() []Rule {
	return append([]Rule(nil), r.rules...)
}

// Owners returns the owners of a slash-separated path relative to the repository root, or nil when none owns it.
func (r *Rules) Owners(path string) []string {
	path = normalizePath(path)
	for i := len(r.rules) - 1; i >= 0; i-- {
		if r.rules[i].re.MatchString(path) {
			return append([]string(nil), r.rules[i].Owners...)
		}
	}
	return nil
}

func normalizePath(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	path = strings.TrimPrefix(path, "./")
	return strings.TrimPrefix(path, "/")
}

func unsupported(pattern string) bool {
	return strings.HasPrefix(pattern, "!") || strings.ContainsAny(pattern, "[]")
}

func splitFields(line string) []string {
	var fields []string
	var cur strings.Builder
	started := false
	flush := func() {
		if started {
			fields = append(fields, cur.String())
			cur.Reset()
			started = false
		}
	}
	rs := []rune(strings.TrimSpace(line))
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == '\\' && i+1 < len(rs) && (rs[i+1] == ' ' || rs[i+1] == '#'):
			cur.WriteRune(rs[i+1])
			started = true
			i++
		case c == '#' && !started:
			flush()
			return fields
		case c == ' ' || c == '\t':
			flush()
		default:
			cur.WriteRune(c)
			started = true
		}
	}
	flush()
	return fields
}

func compile(pattern string) (*regexp.Regexp, error) {
	dirOnly := strings.HasSuffix(pattern, "/")
	body := strings.TrimSuffix(pattern, "/")
	anchored := strings.Contains(body, "/")
	body = strings.TrimPrefix(body, "/")
	var sb strings.Builder
	sb.WriteString("^")
	if !anchored {
		sb.WriteString("(?:.*/)?")
	}
	sb.WriteString(translate(body))
	sb.WriteString(suffix(body, dirOnly))
	return regexp.Compile(sb.String())
}

func suffix(body string, dirOnly bool) string {
	switch {
	case dirOnly:
		return "/.*$"
	case strings.HasSuffix(body, "**"):
		return "$"
	case strings.ContainsAny(lastSegment(body), "*?"):
		return "$"
	default:
		return "(?:/.*)?$"
	}
}

func lastSegment(body string) string {
	return body[strings.LastIndex(body, "/")+1:]
}

func translate(body string) string {
	var sb strings.Builder
	for i := 0; i < len(body); i++ {
		switch c := body[i]; {
		case c == '*' && strings.HasPrefix(body[i:], "**/"):
			sb.WriteString("(?:.*/)?")
			i += 2
		case c == '*' && strings.HasPrefix(body[i:], "**"):
			sb.WriteString(".*")
			i++
		case c == '*':
			sb.WriteString("[^/]*")
		case c == '?':
			sb.WriteString("[^/]")
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return sb.String()
}
