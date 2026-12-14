package covprofile

import (
	"fmt"
	"strings"
	"testing"
)

func sscanfLine(line string) (Block, bool) {
	colon := strings.LastIndex(line, ":")
	if colon < 0 {
		return Block{}, false
	}
	b := Block{File: []byte(line[:colon])}
	n, err := fmt.Sscanf(line[colon+1:], "%d.%d,%d.%d %d %d", &b.StartLine, &b.StartCol, &b.EndLine, &b.EndCol, &b.Stmts, &b.Count)
	if err != nil || n != 6 {
		return Block{}, false
	}
	return b, true
}

func profileLines() []string {
	var lines []string
	for f := 0; f < 40; f++ {
		for i := 0; i < 50; i++ {
			lines = append(lines, fmt.Sprintf("k8s.io/kubernetes/pkg/p%d/file%d.go:%d.%d,%d.%d %d %d", f, f, i*3+1, i%17+2, i*3+3, i%9+1, i%5+1, i*i%7))
		}
	}
	return lines
}

func TestParseLineMatchesSscanf(t *testing.T) {
	valid := profileLines()
	malformed := []string{
		"", "nonsense", "a.go:", "a.go:1.1,2.2", "a.go:1.1,2.2 1", "a.go:1.1,2.2 x 1", "a.go:1,1.2.2 1 1",
		"a.go:1.1;2.2 1 1", "a.go:1.1,2.2 1 1 extra", "a.go:+1.-1,2.2 1 -4", "a.go:  1.1,2.2   1    1",
		"a.go:1.1,2.2 1 99999999999999999999", "a.go:1.1,2.2 1 9223372036854775807", "a.go:1.1,2.2 1 9223372036854775808",
		"a.go:1.1,2.2 1 -9223372036854775808", "a.go:1.1,2.2 1 -9223372036854775809", "a.go:-.1,2.2 1 1", "c:\\x\\a.go:1.1,2.2 1 1",
		"a.go:b.go:1.1,2.2 1 1", ":1.1,2.2 1 1", "a.go:1.1,2.2\t1\t1", "a.go:0x1.1,2.2 1 1", "a.go:1_0.1,2.2 1 1",
	}
	for _, line := range append(valid, malformed...) {
		want, wok := sscanfLine(line)
		got, gok := ParseLine([]byte(line))
		if wok != gok {
			t.Errorf("%q: ok = %v, want %v", line, gok, wok)
			continue
		}
		if !wok {
			continue
		}
		if string(got.File) != string(want.File) || got.StartLine != want.StartLine || got.StartCol != want.StartCol || got.EndLine != want.EndLine || got.EndCol != want.EndCol || got.Stmts != want.Stmts || got.Count != want.Count {
			t.Errorf("%q: got %+v, want %+v", line, got, want)
		}
	}
}

func TestReadModes(t *testing.T) {
	for _, mode := range []string{"set", "count", "atomic"} {
		lines := profileLines()
		in := "mode: " + mode + "\n" + strings.Join(lines, "\n") + "\n\n"
		var n int
		err := Read(strings.NewReader(in), func(b Block) {
			want, _ := sscanfLine(lines[n])
			if string(b.File) != string(want.File) || b.StartLine != want.StartLine || b.Count != want.Count || b.Stmts != want.Stmts {
				t.Fatalf("%s block %d: got %+v, want %+v", mode, n, b, want)
			}
			n++
		})
		if err != nil || n != len(lines) {
			t.Fatalf("%s: n = %d err = %v, want %d", mode, n, err, len(lines))
		}
	}
	for _, in := range []string{"", "a.go:1.1,2.2 1 1\n", "mode: set\nnonsense\n"} {
		if err := Read(strings.NewReader(in), func(Block) {}); err == nil {
			t.Errorf("Read(%q): want error", in)
		}
	}
}
