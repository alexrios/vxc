package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestVetFlag(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".vxlint.yml"), []byte("typed: [govet]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		mode  string
		flags []string
		want  []string
	}{
		{"on", []string{"-short"}, []string{"-short"}},
		{"off", []string{"-short"}, []string{"-vet=off", "-short"}},
		{"auto", nil, []string{"-vet=atomic,bools,buildtag,directive,ifaceassert,nilfunc,slog,stdversion,stringintconv,tests"}},
		{"off", []string{"-vet=all"}, []string{"-vet=all"}},
	}
	for _, tc := range cases {
		if got := vetFlag(t.Context(), tc.mode, root, tc.flags); !slices.Equal(got, tc.want) {
			t.Errorf("%s %q: got %q, want %q", tc.mode, tc.flags, got, tc.want)
		}
	}
	if got := vetFlag(t.Context(), "auto", t.TempDir(), nil); got != nil {
		t.Errorf("auto without .vxlint.yml: got %q, want go test's default", got)
	}
}
