package position

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func unitOf(t *testing.T, name, src string) *Unit {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	units := Units(&analysis.Pass{Fset: fset, Files: []*ast.File{f}}, "")
	if len(units) != 1 {
		t.Fatalf("got %d units, want 1", len(units))
	}
	return units[0]
}

func TestUnitPosAndRedirected(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		redirected bool
		file       string
		line, col  int
		wantLine   int
		wantOffset int
		valid      bool
	}{
		{"plain line", "package a\n\nvar x = 1\n", false, "/w/a.go", 3, 1, 3, 0, true},
		{"plain column", "package a\n\nvar x = 1\n", false, "/w/a.go", 3, 5, 3, 4, true},
		{"plain other file", "package a\n\nvar x = 1\n", false, "/w/b.go", 3, 1, 0, 0, false},
		{"plain past the end", "package a\n\nvar x = 1\n", false, "/w/a.go", 9, 1, 0, 0, false},
		{"plain line zero", "package a\n\nvar x = 1\n", false, "/w/a.go", 0, 1, 0, 0, false},
		{"moved by //line", "package a\n//line /w/b.go:10\nvar x = 1\n", false, "/w/b.go", 10, 1, 3, 0, true},
		{"moved by //line with column", "package a\n//line /w/b.go:10\nvar x = 1\n", false, "/w/b.go", 10, 5, 3, 4, true},
		{"moved by //line, old name", "package a\n//line /w/b.go:10\nvar x = 1\n", false, "/w/a.go", 3, 1, 0, 0, false},
		{"package clause redirected", "//line /w/c.go:1\npackage a\n\nvar x = 1\n", true, "/w/c.go", 3, 1, 4, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := unitOf(t, "/w/a.go", tt.src)
			if got := u.Redirected(); got != tt.redirected {
				t.Fatalf("Redirected() = %v, want %v", got, tt.redirected)
			}
			pos := u.Pos(tt.file, tt.line, tt.col)
			if pos.IsValid() != tt.valid {
				t.Fatalf("Pos(%q, %d, %d) valid = %v, want %v", tt.file, tt.line, tt.col, pos.IsValid(), tt.valid)
			}
			if !tt.valid {
				return
			}
			want := u.File.LineStart(tt.wantLine) + token.Pos(tt.wantOffset)
			if pos != want {
				t.Fatalf("Pos(%q, %d, %d) = %d, want %d", tt.file, tt.line, tt.col, pos, want)
			}
		})
	}
}
