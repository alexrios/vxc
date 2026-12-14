package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/compat"
)

func TestASynthesizedVariableRenameIsEmittedAsAStandaloneSource(t *testing.T) {
	src := "package p\n\nfunc F(a, b int) int {\n\treturn a + b\n}\n"
	run := &compat.Run{Source: func(string) []byte { return []byte(src) }}
	dir := t.TempDir()
	m := compat.Mutant{File: "p.go", Operator: "variable-replacement", Type: "variable_replacement", Line: 3, Column: 8, Original: "a", Replacement: "b", Status: compat.NotViable}
	run.Mutants = []compat.Mutant{m}
	writeEmitIndex(dir, run)
	index, err := os.ReadFile(filepath.Join(dir, "index.tsv"))
	if err != nil || !strings.Contains(string(index), "\tp.go\t3\t8\tvariable_replacement\t") {
		t.Fatalf("index = %q, %v", index, err)
	}
	name := strings.Split(string(index), "\t")[0]
	got, err := os.ReadFile(filepath.Join(dir, "src", name))
	if err != nil || string(got) != "package p\n\nfunc F(b, b int) int {\n\treturn a + b\n}\n" {
		t.Fatalf("source = %q, %v", got, err)
	}
}
