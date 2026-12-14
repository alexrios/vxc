// Package covprofile parses Go coverage profiles without per-line allocation.
package covprofile

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

// ErrMissingMode reports a profile whose first line is not a mode line.
var ErrMissingMode = errors.New("coverage profile: missing mode line")

// Block is one profile line; File aliases the scanner buffer and is valid only inside the visit call.
type Block struct {
	File      []byte
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	Stmts     int
	Count     int
}

// Read streams every block of the profile to visit, failing on a missing mode line or a malformed line.
func Read(r io.Reader, visit func(Block)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	if !sc.Scan() || !bytes.HasPrefix(sc.Bytes(), []byte("mode:")) {
		if err := sc.Err(); err != nil {
			return fmt.Errorf("coverage profile: %w", err)
		}
		return ErrMissingMode
	}
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		b, ok := ParseLine(line)
		if !ok {
			return fmt.Errorf("coverage profile: bad line %q", line)
		}
		visit(b)
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("coverage profile: %w", err)
	}
	return nil
}

// ParseLine parses "file:sl.sc,el.ec stmts count" and reports whether the line is well formed.
func ParseLine(line []byte) (Block, bool) {
	colon := bytes.LastIndexByte(line, ':')
	if colon < 0 {
		return Block{}, false
	}
	b := Block{File: line[:colon]}
	rest := line[colon+1:]
	var ok bool
	if b.StartLine, rest, ok = number(rest); !ok {
		return Block{}, false
	}
	if rest, ok = literal(rest, '.'); !ok {
		return Block{}, false
	}
	if b.StartCol, rest, ok = number(rest); !ok {
		return Block{}, false
	}
	if rest, ok = literal(rest, ','); !ok {
		return Block{}, false
	}
	if b.EndLine, rest, ok = number(rest); !ok {
		return Block{}, false
	}
	if rest, ok = literal(rest, '.'); !ok {
		return Block{}, false
	}
	if b.EndCol, rest, ok = number(rest); !ok {
		return Block{}, false
	}
	if b.Stmts, rest, ok = number(rest); !ok {
		return Block{}, false
	}
	if b.Count, _, ok = number(rest); !ok {
		return Block{}, false
	}
	return b, true
}

func literal(s []byte, c byte) ([]byte, bool) {
	if len(s) == 0 || s[0] != c {
		return s, false
	}
	return s[1:], true
}

func number(s []byte) (int, []byte, bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	start := i
	var v uint64
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		d := uint64(s[i] - '0')
		if v > (1<<63)/10 || v*10+d > 1<<63 {
			return 0, s, false
		}
		v = v*10 + d
		i++
	}
	if i == start {
		return 0, s, false
	}
	if neg {
		return int(-int64(v)), s[i:], true
	}
	if v > 1<<63-1 {
		return 0, s, false
	}
	return int(v), s[i:], true
}
