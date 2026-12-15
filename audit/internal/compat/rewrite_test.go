package compat

import (
	"bytes"
	"go/parser"
	"go/printer"
	"go/token"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var rewriteEdits = []string{"", "}", "{", "/*", "*/", "`", "\"", "// x", "//go:build linux", "import \"fmt\"", "var q = 1", "func z() {}", "x := 1", "\tx\ty", "return", "é", "\tif a {", "} else {", "\t_ = 1 /* c */ // d", "type T struct{ a int }"}

func editLine(r *rand.Rand, line string) string {
	switch r.IntN(4) {
	case 0:
		return rewriteEdits[r.IntN(len(rewriteEdits))]
	case 1:
		return line + rewriteEdits[r.IntN(len(rewriteEdits))]
	case 2:
		for _, op := range []string{" + ", " == ", " < ", " && ", "++", " := ", "("} {
			if strings.Contains(line, op) {
				return strings.Replace(line, op, " - ", 1)
			}
		}
	}
	if len(line) == 0 {
		return "x"
	}
	i := r.IntN(len(line))
	return line[:i] + "a" + line[i:]
}

func formerChecksum(file, mutated string) string {
	if mutated == "" {
		return mutantChecksum(nil)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, mutated, parser.ParseComments)
	if err != nil {
		return mutantChecksum([]byte(mutated))
	}
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, f); err != nil {
		return mutantChecksum([]byte(mutated))
	}
	return mutantChecksum(b.Bytes())
}

func TestReplacedChecksumEqualsPrintingTheWholeFile(t *testing.T) {
	dirs := []string{"go/printer", "go/ast", "strings", "net/http", "encoding/json", "text/tabwriter", "runtime", "go/printer/testdata"}
	perDir, edits := 6, 12
	if os.Getenv("VXAUDIT_REWRITE_FILES") != "" {
		perDir, edits = 1000, 40
	}
	r := rand.New(rand.NewPCG(1, 2))
	fast, total := 0, 0
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(runtime.GOROOT(), "src", dir, "*"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v, %d files", dir, err, len(files))
		}
		r.Shuffle(len(files), func(i, j int) { files[i], files[j] = files[j], files[i] })
		n := 0
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil || len(data) > 1<<16 || !strings.Contains(string(data), "package ") {
				continue
			}
			if n++; n > perDir {
				break
			}
			s := newSourceText(data)
			s.rewrites = 1
			for range edits {
				line := r.IntN(s.lineCount())
				with := editLine(r, s.line(line))
				got, want := s.replacedChecksum(line, with), formerChecksum("x.go", s.replaced(line, with))
				total++
				if b := s.rewrite; b != nil && b.around(line) != nil && b.around(line).head != nil {
					fast++
				}
				if got != want {
					t.Fatalf("%s line %d replaced by %q: %s, want %s", f, line+1, with, got, want)
				}
			}
		}
	}
	if fast < total/2 {
		t.Fatalf("the block path served %d of %d edits", fast, total)
	}
}
