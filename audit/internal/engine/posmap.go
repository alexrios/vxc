package engine

import (
	"bytes"
	"sort"
)

// PosMap translates line and column positions of a schemata-rewritten file back to the original file.
type PosMap struct {
	rewritten []int
	original  []int
	tops      []Span
	nested    []Span
}

// NewPosMap builds the translation for orig rewritten into rewritten through spans.
func NewPosMap(orig, rewritten []byte, spans []Span) *PosMap {
	m := &PosMap{rewritten: lineStarts(rewritten), original: lineStarts(orig)}
	for _, sp := range spans {
		if sp.Depth == 0 {
			m.tops = append(m.tops, sp)
		} else {
			m.nested = append(m.nested, sp)
		}
	}
	sort.Slice(m.tops, func(i, j int) bool { return m.tops[i].Start < m.tops[j].Start })
	sort.Slice(m.nested, func(i, j int) bool { return m.nested[i].Start < m.nested[j].Start })
	return m
}

// Original returns the original line and column of a rewritten position; text an edit synthesised maps to the nearest original edge.
func (m *PosMap) Original(line, col int) (int, int) {
	off := m.offset(m.rewritten, line, col)
	return m.position(m.original, m.translate(off))
}

func (m *PosMap) translate(off int) int {
	delta := 0
	for _, sp := range m.tops {
		switch {
		case off < sp.Start:
			return off - delta
		case off < sp.End:
			return m.inside(sp, off, 0)
		}
		delta = sp.End - sp.To
	}
	return off - delta
}

func (m *PosMap) inside(sp Span, off, depth int) int {
	switch {
	case sp.InStart < 0 || off < sp.InStart:
		return sp.From
	case off >= sp.InEnd:
		return sp.To
	}
	cursor, cursorOut := sp.From, sp.InStart
	for _, child := range m.nested {
		if child.Depth != depth+1 || child.Start < sp.InStart || child.End > sp.InEnd {
			continue
		}
		switch {
		case off < child.Start:
			return cursor + off - cursorOut
		case off < child.End:
			return m.inside(child, off, depth+1)
		}
		cursor, cursorOut = child.To, child.End
	}
	return cursor + off - cursorOut
}

func (m *PosMap) offset(starts []int, line, col int) int {
	if line < 1 {
		return 0
	}
	if line > len(starts) {
		line = len(starts)
	}
	return starts[line-1] + col - 1
}

func (m *PosMap) position(starts []int, off int) (int, int) {
	line := sort.Search(len(starts), func(i int) bool { return starts[i] > off })
	if line < 1 {
		line = 1
	}
	return line, off - starts[line-1] + 1
}

func lineStarts(src []byte) []int {
	starts := []int{0}
	for i := 0; ; {
		at := bytes.IndexByte(src[i:], '\n')
		if at < 0 {
			return starts
		}
		i += at + 1
		starts = append(starts, i)
	}
}
