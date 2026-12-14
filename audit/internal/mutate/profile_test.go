package mutate

import (
	"strings"
	"testing"
)

func TestParseProfile(t *testing.T) {
	in := "mode: set\nexample.com/p/a.go:5.20,7.2 1 1\nexample.com/p/a.go:9.10,10.3 2 0\n\n"
	blocks, err := parseProfile(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []block{
		{File: "example.com/p/a.go", StartLine: 5, StartCol: 20, EndLine: 7, EndCol: 2, Stmts: 1, Count: 1},
		{File: "example.com/p/a.go", StartLine: 9, StartCol: 10, EndLine: 10, EndCol: 3, Stmts: 2, Count: 0},
	}
	if len(blocks) != len(want) {
		t.Fatalf("blocks = %+v", blocks)
	}
	for i := range want {
		if blocks[i] != want[i] {
			t.Errorf("block %d = %+v, want %+v", i, blocks[i], want[i])
		}
	}
}

func TestParseProfileErrors(t *testing.T) {
	for _, in := range []string{"", "a.go:1.1,2.2 1 1\n", "mode: set\nnonsense\n", "mode: set\na.go:1.1,2.2 x 1\n"} {
		if _, err := parseProfile(strings.NewReader(in)); err == nil {
			t.Errorf("parseProfile(%q): want error", in)
		}
	}
}
