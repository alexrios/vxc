package engine

import (
	"strings"
	"testing"
)

func TestStatementRemovalKeepsTheIdentifiersOfTheRemovedStatementUsed(t *testing.T) {
	src := opsPrelude + "type box struct{ n int }\n\nconst limit = 3\n\nfunc F(b *box, buf []byte) int {\n\tx := 1\n\tx = x + limit\n\tcopy(buf[1:], buf)\n\tb.n = 4\n\treturn x\n}\n"
	want := map[string]string{
		"x = x + limit":      "_, _ = x, x",
		"copy(buf[1:], buf)": "_, _ = buf, buf",
		"b.n = 4":            "_ = b.n",
	}
	got := map[string]string{}
	for _, s := range collectOps(t, src, StatementRemove) {
		out := applyReal(src, s.Real)
		if errs := typeErrors(t, out); len(errs) > 0 {
			t.Errorf("%s: mutant does not compile: %v\n%s", s.Original, errs, out)
		}
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "_") && strings.Contains(line, " = ") && !strings.Contains(line, "errors") && !strings.Contains(line, "time") {
				got[s.Original] = strings.TrimSpace(line)
			}
		}
	}
	for orig, text := range want {
		if got[orig] != text {
			t.Errorf("%q: got %q, want %q", orig, got[orig], text)
		}
	}
}
