package compat

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

type mutation struct {
	src     *sourceText
	line    int
	with    string
	applied bool
}

func mutationOf(run *Run, m Mutant) mutation {
	if run.Source == nil {
		return mutation{src: newSourceText(nil)}
	}
	s := run.text(m.File)
	if m.Line < 1 || m.Line > s.lineCount() {
		return mutation{src: s}
	}
	with, ok := spliceLine(s.line(m.Line-1), m)
	if !ok || len(s.text) == len(s.line(m.Line-1)) && with == "" {
		return mutation{src: s}
	}
	return mutation{src: s, line: m.Line - 1, with: with, applied: true}
}

func (c mutation) text() string {
	if !c.applied {
		return ""
	}
	return c.src.replaced(c.line, c.with)
}

func (c mutation) diff() string {
	if !c.applied {
		return ""
	}
	with := strings.Split(c.with, "\n")
	mutated := func(i int) string {
		switch {
		case i < c.line:
			return c.src.line(i)
		case i < c.line+len(with):
			return with[i-c.line]
		}
		return c.src.line(i - len(with) + 1)
	}
	start := max(c.line-3, 0)
	end := min(c.line+4, c.src.lineCount())
	b := make([]byte, 0, 512)
	b = append(b, "--- Original\n+++ New\n@@ -"...)
	for _, sep := range []string{" +", " @@\n"} {
		b = strconv.AppendInt(b, int64(start+1), 10)
		b = append(b, ',')
		b = strconv.AppendInt(b, int64(end-start), 10)
		b = append(b, sep...)
	}
	for i := start; i < end; i++ {
		was, is := c.src.line(i), mutated(i)
		if was == is {
			b = append(append(append(b, ' '), was...), '\n')
			continue
		}
		b = append(append(append(b, '-'), was...), '\n')
		b = append(append(append(b, '+'), is...), '\n')
	}
	return string(b)
}

type quotedText struct {
	text   string
	starts []int
}

func quoted(s string) string {
	b := report.AppendQuoted(make([]byte, 0, len(s)+len(s)/8+2), s)
	return string(b[1 : len(b)-1])
}

func (s *sourceText) quote() *quotedText {
	if s.quoted != nil {
		return s.quoted
	}
	q := &quotedText{text: quoted(s.text), starts: make([]int, 1, len(s.starts))}
	for off := 0; len(q.starts) < len(s.starts); {
		off += strings.IndexByte(q.text[off:], '\\')
		if q.text[off+1] == 'n' {
			q.starts = append(q.starts, off+2)
		}
		off += 2
	}
	s.quoted = q
	return q
}

type mutestingEntry struct {
	mutation
	name, file, diff, output string
	start                    int64
}

func (e mutestingEntry) mutant() mutestingMutant {
	return mutestingMutant{Mutator: mutestingMutator{MutatorName: e.name, OriginalFilePath: e.file}, Diff: e.diff}
}

func (e mutestingEntry) write(w *bufio.Writer) {
	q := e.src.quote()
	put := func(parts ...string) {
		for _, p := range parts {
			_, _ = w.WriteString(p)
		}
	}
	put(`{"mutator":{"mutatorName":"`, quoted(e.name), `","originalSourceCode":"`, q.text, `","mutatedSourceCode":"`)
	if e.applied {
		tail := len(q.text)
		if e.line+1 < len(q.starts) {
			tail = q.starts[e.line+1] - len(`\n`)
		}
		put(q.text[:q.starts[e.line]], quoted(e.with), q.text[tail:])
	}
	put(`","originalFilePath":"`, quoted(e.file), `","originalStartLine":`, strconv.FormatInt(e.start, 10), `},"diff":"`, quoted(e.diff), `"`)
	if e.output != "" {
		put(`,"processOutput":"`, quoted(e.output), `"`)
	}
	put(`}`)
}

type mutestingLists struct {
	stats                               mutestingStats
	escaped, timeouted, killed, errored []mutestingEntry
}

func (r *mutestingLists) write(out io.Writer) error {
	stats, err := json.Marshal(r.stats)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(out, 1<<16)
	_, _ = w.WriteString(`{"stats":` + string(stats))
	for _, l := range []struct {
		name    string
		entries []mutestingEntry
	}{{"escaped", r.escaped}, {"timeouted", r.timeouted}, {"killed", r.killed}, {"errored", r.errored}} {
		_, _ = w.WriteString(`,"` + l.name + `":[`)
		for i, e := range l.entries {
			if i > 0 {
				_ = w.WriteByte(',')
			}
			e.write(w)
		}
		_ = w.WriteByte(']')
	}
	_ = w.WriteByte('}')
	return w.Flush()
}

func (r *mutestingLists) save(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	err = r.write(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func (r *mutestingLists) page() []byte {
	rep := mutestingReport{Stats: r.stats}
	for _, e := range r.escaped {
		rep.Escaped = append(rep.Escaped, e.mutant())
	}
	return MutestingHTML(rep)
}
