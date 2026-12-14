package yamlmini

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Node is one parsed YAML value: a scalar, a list or a mapping with its key order, tagged with its source line.
type Node struct {
	Scalar string
	Null   bool
	List   []*Node
	Keys   []string
	M      map[string]*Node
	IsMap  bool
	IsList bool
	Line   int
}

type yamlLine struct {
	indent int
	text   string
	no     int
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

// Parse reads the YAML subset of the peer configs and the vxaudit config; anchors, tags and block scalars are an error.
func Parse(data []byte) (*Node, error) {
	lines, err := yamlLines(string(data))
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return &Node{IsMap: true, M: map[string]*Node{}}, nil
	}
	p := &yamlParser{lines: lines}
	n, err := p.node(lines[0].indent)
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.lines) {
		return nil, fmt.Errorf("line %d: unexpected indentation", p.lines[p.pos].no)
	}
	return n, nil
}

func yamlLines(src string) ([]yamlLine, error) {
	var out []yamlLine
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		text := strings.TrimRight(stripComment(raw), " \t")
		trimmed := strings.TrimLeft(text, " ")
		if trimmed == "" || trimmed == "---" || trimmed == "..." {
			continue
		}
		if strings.HasPrefix(trimmed, "\t") || strings.Contains(text[:len(text)-len(trimmed)], "\t") {
			return nil, fmt.Errorf("line %d: tab indentation", i+1)
		}
		out = append(out, yamlLine{indent: len(text) - len(trimmed), text: trimmed, no: i + 1})
	}
	return out, nil
}

func stripComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			if i == 0 || strings.ContainsRune(" \t[{,:-", rune(s[i-1])) {
				quote = c
			}
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

func isFlowLine(text string) bool {
	return (strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]")) || (strings.HasPrefix(text, "{") && strings.HasSuffix(text, "}"))
}

func isSeqItem(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

func (p *yamlParser) node(indent int) (*Node, error) {
	l := p.lines[p.pos]
	if isSeqItem(l.text) {
		return p.seq(indent)
	}
	if _, _, ok := splitKey(l.text); ok {
		return p.mapping(indent)
	}
	return nil, fmt.Errorf("line %d: want a mapping or a list, got %q", l.no, l.text)
}

func (p *yamlParser) mapping(indent int) (*Node, error) {
	n := &Node{IsMap: true, M: map[string]*Node{}, Line: p.lines[p.pos].no}
	for p.pos < len(p.lines) && p.lines[p.pos].indent == indent && !isSeqItem(p.lines[p.pos].text) {
		l := p.lines[p.pos]
		key, rest, ok := splitKey(l.text)
		if !ok {
			return nil, fmt.Errorf("line %d: want key: value, got %q", l.no, l.text)
		}
		p.pos++
		child, err := p.value(indent, rest, l.no)
		if err != nil {
			return nil, err
		}
		if _, dup := n.M[key]; !dup {
			n.Keys = append(n.Keys, key)
		}
		n.M[key] = child
	}
	return n, nil
}

func (p *yamlParser) value(indent int, rest string, no int) (*Node, error) {
	if rest != "" {
		return yamlScalar(rest, no)
	}
	if p.pos >= len(p.lines) {
		return &Node{Null: true, Line: no}, nil
	}
	next := p.lines[p.pos]
	switch {
	case next.indent > indent && isFlowLine(next.text):
		p.pos++
		return yamlScalar(next.text, next.no)
	case next.indent > indent:
		return p.node(next.indent)
	case next.indent == indent && isSeqItem(next.text):
		return p.seq(indent)
	}
	return &Node{Null: true, Line: no}, nil
}

func (p *yamlParser) seq(indent int) (*Node, error) {
	n := &Node{IsList: true, Line: p.lines[p.pos].no}
	for p.pos < len(p.lines) && p.lines[p.pos].indent == indent && isSeqItem(p.lines[p.pos].text) {
		l := p.lines[p.pos]
		after := strings.TrimPrefix(l.text, "-")
		rest := strings.TrimLeft(after, " ")
		offset := indent + 1 + len(after) - len(rest)
		var item *Node
		var err error
		switch {
		case rest == "":
			p.pos++
			item, err = p.value(indent, "", l.no)
		case isInlineMap(rest):
			p.lines[p.pos] = yamlLine{indent: offset, text: rest, no: l.no}
			item, err = p.mapping(offset)
		default:
			p.pos++
			item, err = yamlScalar(rest, l.no)
		}
		if err != nil {
			return nil, err
		}
		n.List = append(n.List, item)
	}
	return n, nil
}

func isInlineMap(s string) bool {
	if s == "" || strings.ContainsAny(s[:1], "[{\"'") {
		return false
	}
	_, _, ok := splitKey(s)
	return ok
}

func splitKey(s string) (key, rest string, ok bool) {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && i == 0:
			quote = c
		case c == ':' && (i+1 == len(s) || s[i+1] == ' '):
			return unquote(strings.TrimSpace(s[:i])), strings.TrimSpace(s[i+1:]), true
		}
	}
	return "", "", false
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func yamlScalar(s string, no int) (*Node, error) {
	switch s[0] {
	case '&', '*', '!', '|', '>':
		return nil, fmt.Errorf("line %d: unsupported YAML construct %q", no, s)
	case '[':
		return yamlFlowList(s, no)
	case '{':
		return yamlFlowMap(s, no)
	}
	if s == "~" || s == "null" {
		return &Node{Null: true, Line: no}, nil
	}
	return &Node{Scalar: unquote(s), Line: no}, nil
}

func splitFlow(s string) []string {
	var parts []string
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ',':
			parts = append(parts, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" || len(parts) > 0 {
		parts = append(parts, tail)
	}
	return parts
}

func yamlFlowList(s string, no int) (*Node, error) {
	if !strings.HasSuffix(s, "]") {
		return nil, fmt.Errorf("line %d: flow list must close on the same line", no)
	}
	n := &Node{IsList: true, Line: no}
	for _, part := range splitFlow(s[1 : len(s)-1]) {
		if part == "" {
			continue
		}
		item, err := yamlScalar(part, no)
		if err != nil {
			return nil, err
		}
		n.List = append(n.List, item)
	}
	return n, nil
}

func yamlFlowMap(s string, no int) (*Node, error) {
	if !strings.HasSuffix(s, "}") {
		return nil, fmt.Errorf("line %d: flow map must close on the same line", no)
	}
	n := &Node{IsMap: true, M: map[string]*Node{}, Line: no}
	for _, part := range splitFlow(s[1 : len(s)-1]) {
		if part == "" {
			continue
		}
		key, rest, ok := splitKey(part)
		if !ok {
			return nil, fmt.Errorf("line %d: want key: value in flow map, got %q", no, part)
		}
		child := &Node{Null: true, Line: no}
		if rest != "" {
			var err error
			if child, err = yamlScalar(rest, no); err != nil {
				return nil, err
			}
		}
		n.Keys = append(n.Keys, key)
		n.M[key] = child
	}
	return n, nil
}

// Leaf is one scalar or list value of a flattened tree under its dotted key path.
type Leaf struct {
	Key    string
	Values []string
	Line   int
}

// Flatten lists the leaves of n in source order under dotted key paths.
func Flatten(n *Node) []Leaf {
	var out []Leaf
	walk(n, "", &out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

func walk(n *Node, prefix string, out *[]Leaf) {
	switch {
	case n.IsMap:
		for _, k := range n.Keys {
			child := n.M[k]
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			if child.IsMap && len(child.Keys) == 0 {
				*out = append(*out, Leaf{Key: key, Line: child.Line})
				continue
			}
			walk(child, key, out)
		}
	case n.IsList:
		*out = append(*out, Leaf{Key: prefix, Values: listValues(n), Line: n.Line})
	case n.Null:
		*out = append(*out, Leaf{Key: prefix, Line: n.Line})
	default:
		*out = append(*out, Leaf{Key: prefix, Values: []string{n.Scalar}, Line: n.Line})
	}
}

func listValues(n *Node) []string {
	vals := make([]string, 0, len(n.List))
	for _, item := range n.List {
		if item.IsMap || item.IsList {
			return []string{fmt.Sprintf("%d entries", len(n.List))}
		}
		vals = append(vals, item.Scalar)
	}
	return vals
}
