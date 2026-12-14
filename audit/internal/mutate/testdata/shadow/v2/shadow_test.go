package shadow

import "testing"

func TestRewrite(t *testing.T) {
	if got := Rewrite("a", "b"); got != "b" {
		t.Errorf("Rewrite = %q", got)
	}
	if got := Rewrite("a", "a"); got != "a" {
		t.Errorf("Rewrite = %q", got)
	}
}
