package migrate

import (
	"path"
	"strings"
)

type token struct {
	text       string
	start, end int
	op         bool
}

const shellOps = "&|;<>()"

func shellTokens(line string) []token {
	var out []token
	i := 0
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case strings.IndexByte(shellOps, c) >= 0:
			j := i
			for j < len(line) && strings.IndexByte(shellOps, line[j]) >= 0 {
				j++
			}
			out = append(out, token{text: line[i:j], start: i, end: j, op: true})
			i = j
		default:
			j := wordEnd(line, i)
			text := unquoteShell(line[i:j])
			redirect := isDigits(text) && j < len(line) && (line[j] == '>' || line[j] == '<')
			out = append(out, token{text: text, start: i, end: j, op: redirect})
			i = j
		}
	}
	return out
}

func wordEnd(line string, i int) int {
	var quote byte
	for i < len(line) {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ' ' || c == '\t' || strings.IndexByte(shellOps, c) >= 0:
			return i
		}
		i++
	}
	return i
}

func unquoteShell(w string) string {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(w); i++ {
		c := w[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case quote == '"' && c == '\\' && i+1 < len(w):
			i++
			b.WriteByte(w[i])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type invocation struct {
	binary string
	args   []string
	start  int
	end    int
	cont   bool
}

var commandPrefixes = map[string]bool{"sudo": true, "time": true, "nice": true, "exec": true, "env": true, "then": true, "do": true, "else": true, "if": true, "!": true, "-": true, "run:": true}

func findInvocations(line string, binaries []string) []invocation {
	toks := shellTokens(line)
	var out []invocation
	cmdPos := true
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.op {
			cmdPos = true
			continue
		}
		name, skipped := stripMakePrefix(t.text)
		if cmdPos && isBinary(name, binaries) {
			inv := invocation{binary: path.Base(name), start: t.start + skipped, end: t.end}
			for i+1 < len(toks) && !toks[i+1].op {
				i++
				inv.args = append(inv.args, toks[i].text)
				inv.end = toks[i].end
			}
			inv.cont = strings.HasSuffix(strings.TrimRight(line, " \t"), "\\")
			out = append(out, inv)
			cmdPos = false
			continue
		}
		cmdPos = commandPrefixes[t.text] || (cmdPos && isAssignment(t.text))
	}
	return out
}

func isAssignment(text string) bool {
	k := strings.IndexByte(text, '=')
	return k > 0 && !strings.ContainsAny(text[:k], "/-")
}

func stripMakePrefix(text string) (string, int) {
	n := 0
	for n < len(text)-1 && strings.IndexByte("@+-", text[n]) >= 0 {
		n++
	}
	return text[n:], n
}

func isBinary(name string, binaries []string) bool {
	base := path.Base(name)
	for _, b := range binaries {
		if base == b {
			return true
		}
	}
	return false
}

type flagKind int

const (
	kindBool flagKind = iota
	kindValue
)

type flagSpec struct {
	key  string
	kind flagKind
}

type flagTable map[string]flagSpec

func parseFlags(args []string, tab flagTable, source string) (sets []setting, positional []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		val, hasVal := "", false
		if k := strings.IndexByte(name, '='); k >= 0 {
			name, val, hasVal = name[:k], name[k+1:], true
		}
		spec, known := tab[name]
		if !known {
			sets = append(sets, setting{key: "flag:" + name, values: optional(val, hasVal), source: source})
			continue
		}
		if spec.kind == kindValue && !hasVal && i+1 < len(args) {
			i++
			val, hasVal = args[i], true
		}
		sets = append(sets, setting{key: spec.key, values: optional(val, hasVal), source: source})
	}
	return sets, positional
}

func optional(v string, ok bool) []string {
	if !ok {
		return nil
	}
	return []string{v}
}
