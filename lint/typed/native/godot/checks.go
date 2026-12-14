package godot

import (
	"go/token"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

const (
	noPeriodMessage  = "Comment should end in a period"
	noCapitalMessage = "Sentence should start with a capital letter"
)

var (
	lastChars = []string{".", "?", "!", ".)", "?)", "!)", "。", "？", "！", "。）", "？）", "！）", specialReplacer}

	abbreviations = []string{
		"i.e.", "i. e.", "e.g.", "e. g.", "etc.",
		"I.e.", "I. e.", "E.g.", "E. g.", "Etc.",
		"I.E.", "I. E.", "E.G.", "E. G.", "ETC.",
	}

	tags = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^\+?[a-z0-9-]+:`) })

	hashtags = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^#[a-z]+($|\s)`) })

	endURL = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`[a-z]+://[^\s]+$`) })
)

func checkComments(comments []comment, settings Settings) []Issue {
	var issues []Issue
	for _, c := range comments {
		if settings.Period {
			if iss := checkPeriod(c); iss != nil {
				issues = append(issues, *iss)
			}
		}
		if settings.Capital {
			if iss := checkCapital(c); len(iss) > 0 {
				issues = append(issues, iss...)
			}
		}
	}
	return issues
}

func checkPeriod(c comment) *Issue {
	lines := strings.Split(c.text, "\n")

	var hasLetters bool
	for _, line := range lines {
		for _, c := range line {
			if unicode.IsLetter(c) {
				hasLetters = true
				break
			}
		}
	}
	if !hasLetters {
		return nil
	}

	var found bool
	var line string
	var pos position
	for i := len(lines) - 1; i >= 0; i-- {
		line = strings.TrimRightFunc(lines[i], unicode.IsSpace)
		if line == "" {
			continue
		}
		found = true
		pos.line = i + 1
		break
	}

	if !found {
		return nil
	}

	if hasSuffix(line, lastChars) {
		return nil
	}

	pos.column = len(line) + 1

	pos.column += strings.Index(
		c.lines[pos.line-1],
		strings.Split(c.text, "\n")[pos.line-1],
	)

	offset := c.start.Offset - (c.start.Column - 1)
	for i := 0; i < pos.line-1; i++ {
		offset += len(c.lines[i]) + 1
	}

	iss := Issue{
		Pos: token.Position{
			Filename: c.start.Filename,
			Offset:   offset,
			Line:     pos.line + c.start.Line - 1,
			Column:   pos.column,
		},
		Message: noPeriodMessage,
	}

	original := c.lines[pos.line-1]
	if len(original) < iss.Pos.Column-1 {
		return nil
	}
	iss.Replacement = original[:iss.Pos.Column-1] + "." +
		original[iss.Pos.Column-1:]

	c.lines[pos.line-1] = iss.Replacement

	return &iss
}

func checkCapital(c comment) []Issue {
	for _, abbr := range abbreviations {
		repl := strings.ReplaceAll(abbr, ".", "_")
		c.text = strings.ReplaceAll(c.text, abbr, repl)
	}

	const empty, endChar, endOfSentence = 1, 2, 3

	var pp []position
	pos := position{line: 1}
	state := endOfSentence
	if c.decl {
		state = empty
	}
	for _, r := range c.text {
		s := string(r)

		pos.column++
		if s == "\n" {
			pos.line++
			pos.column = 0
			if state == endChar {
				state = endOfSentence
			}
			continue
		}
		if s == "." || s == "!" || s == "?" {
			state = endChar
			continue
		}
		if s == ")" && state == endChar {
			continue
		}
		if s == " " {
			if state == endChar {
				state = endOfSentence
			}
			continue
		}
		if state == endOfSentence && unicode.IsLower(r) {
			pp = append(pp, position{
				line:   pos.line,
				column: runeToByteColumn(c.lines[pos.line-1], pos.column),
			})
		}
		state = empty
	}
	if len(pp) == 0 {
		return nil
	}

	issues := make([]Issue, len(pp))
	for i, pos := range pp {
		isBlock := strings.HasPrefix(c.lines[0], "/*")
		if (isBlock && pos.line == 1) || !isBlock {
			pos.column += 2
		}

		offset := c.start.Offset - (c.start.Column - 1)
		for i := 0; i < pos.line-1; i++ {
			offset += len(c.lines[i]) + 1
		}

		iss := Issue{
			Pos: token.Position{
				Filename: c.start.Filename,
				Offset:   offset,
				Line:     pos.line + c.start.Line - 1,
				Column:   pos.column + c.start.Column - 1,
			},
			Message: noCapitalMessage,
		}

		original := c.lines[pos.line-1]
		col := byteToRuneColumn(original, iss.Pos.Column) - 1
		rep := string(unicode.ToTitle([]rune(original)[col]))
		if len(original) < iss.Pos.Column-1+len(rep) {
			continue
		}
		iss.Replacement = original[:iss.Pos.Column-1] + rep +
			original[iss.Pos.Column-1+len(rep):]

		c.lines[pos.line-1] = iss.Replacement

		issues[i] = iss
	}

	return issues
}

func isSpecialBlock(comment string) bool {
	if strings.HasPrefix(comment, "/*") && (strings.Contains(comment, "#include") ||
		strings.Contains(comment, "#define")) {
		return true
	}

	if strings.HasPrefix(comment, "// Output:") ||
		strings.HasPrefix(comment, "// Unordered output:") {
		return true
	}
	return false
}

func isSpecialLine(comment string) bool {
	if strings.HasPrefix(comment, "//export ") {
		return true
	}

	comment = strings.TrimPrefix(comment, "//")
	comment = strings.TrimPrefix(comment, "/*")

	if strings.HasPrefix(comment, "  ") ||
		strings.HasPrefix(comment, " \t") ||
		strings.HasPrefix(comment, "\t") {
		return true
	}

	comment = strings.TrimSpace(comment)
	if tags().MatchString(comment) ||
		hashtags().MatchString(comment) ||
		endURL().MatchString(comment) ||
		strings.HasPrefix(comment, "+build") {
		return true
	}

	return false
}

func hasSuffix(s string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	return false
}

func byteToRuneColumn(s string, i int) int {
	return len([]rune(s[:i-1])) + 1
}

func runeToByteColumn(s string, i int) int {
	return len(string([]rune(s)[:i-1])) + 1
}
