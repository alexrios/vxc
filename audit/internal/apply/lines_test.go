package apply

import (
	"strings"
	"testing"
)

func TestRewriteKeepsLineNumbers(t *testing.T) {
	src := "package p\n\nimport (\n\t\"strings\"\n\t\"testing\"\n)\n\n// TestGone is removed.\nfunc TestGone(t *testing.T) {\n\t_ = strings.ToUpper(\"x\")\n}\n\nfunc TestKept(t *testing.T) {\n\tt.Log(\"line 14\")\n}\n"
	out, bare, _, err := rewrite("p_test.go", []byte(src), map[string]bool{"TestGone": true})
	if err != nil || bare {
		t.Fatalf("rewrite: bare=%v err=%v", bare, err)
	}
	lines := strings.Split(out, "\n")
	if got := strings.TrimSpace(lines[13]); got != `t.Log("line 14")` {
		t.Fatalf("line 14 = %q, want the kept statement at its original line:\n%s", got, out)
	}
	if strings.Contains(out, "TestGone") || strings.Contains(out, `"strings"`) {
		t.Fatalf("removed test or its import survived:\n%s", out)
	}
}
