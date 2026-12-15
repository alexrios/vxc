package fixapply_test

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/internal/fixapply"
)

func TestMergeCoalescesIdenticalAndRejectsConflict(t *testing.T) {
	x := []fixapply.Edit{{Start: 0, End: 3, New: "foo"}}
	y := []fixapply.Edit{{Start: 0, End: 3, New: "foo"}}
	merged, ok := fixapply.Merge(x, y)
	if !ok || len(merged) != 1 || merged[0] != x[0] {
		t.Fatalf("coalesce = %v, %v", merged, ok)
	}

	conflict := []fixapply.Edit{{Start: 0, End: 3, New: "bar"}}
	if _, ok := fixapply.Merge(x, conflict); ok {
		t.Fatal("expected conflict for unequal edits at same range")
	}

	insA := []fixapply.Edit{{Start: 5, End: 5, New: "a"}}
	insB := []fixapply.Edit{{Start: 5, End: 5, New: "b"}}
	merged, ok = fixapply.Merge(insA, insB)
	if !ok || len(merged) != 2 || merged[0].New != "a" || merged[1].New != "b" {
		t.Fatalf("same-point insertions = %v, %v", merged, ok)
	}
}

func TestFormatSourceRemoveImports(t *testing.T) {
	pkgNames := map[string]string{
		"fmt":     "fmt",
		"os":      "os",
		"strings": "strings",
	}

	t.Run("removes single unused import", func(t *testing.T) {
		src := []byte("package p\n\nimport \"fmt\"\n\nfunc f() int { return 1 }\n")
		got, err := fixapply.FormatSourceRemoveImports(pkgNames, src)
		if err != nil {
			t.Fatal(err)
		}
		want := "package p\n\nfunc f() int { return 1 }\n"
		if string(got) != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("removes unused import from group cleanly", func(t *testing.T) {
		src := []byte("package p\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"strings\"\n)\n\nvar _ = os.Args\n")
		got, err := fixapply.FormatSourceRemoveImports(pkgNames, src)
		if err != nil {
			t.Fatal(err)
		}
		want := "package p\n\nimport (\n\t\"os\"\n)\n\nvar _ = os.Args\n"
		if string(got) != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("keeps blank and dot imports and removes unused alias", func(t *testing.T) {
		src := []byte("package p\n\nimport (\n\t_ \"fmt\"\n\t. \"os\"\n\ts \"strings\"\n)\n\nfunc f() {}\n")
		got, err := fixapply.FormatSourceRemoveImports(pkgNames, src)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), `_ "fmt"`) || !strings.Contains(string(got), `. "os"`) {
			t.Fatalf("blank or dot import removed:\n%s", got)
		}
		if strings.Contains(string(got), `"strings"`) {
			t.Fatalf("unused aliased import kept:\n%s", got)
		}
	})

	t.Run("removes import shadowed by local variable", func(t *testing.T) {
		src := []byte("package p\n\nimport \"fmt\"\n\nfunc f() {\n\tfmt := 1\n\t_ = fmt\n}\n")
		got, err := fixapply.FormatSourceRemoveImports(pkgNames, src)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), `"fmt"`) {
			t.Fatalf("shadowed unused import kept:\n%s", got)
		}
	})

	t.Run("removes unused first section without leaving blank line", func(t *testing.T) {
		src := []byte("package p\n\nimport (\n\t\"fmt\"\n\n\t\"os\"\n\t\"strings\"\n)\n\nvar _, _ = os.Args, strings.TrimSpace\n")
		got, err := fixapply.FormatSourceRemoveImports(pkgNames, src)
		if err != nil {
			t.Fatal(err)
		}
		want := "package p\n\nimport (\n\t\"os\"\n\t\"strings\"\n)\n\nvar _, _ = os.Args, strings.TrimSpace\n"
		if string(got) != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("keeps import used in generic receiver", func(t *testing.T) {
		src := []byte("package p\n\nimport \"fmt\"\n\ntype Box[T any] struct{}\n\nfunc (b *Box[T]) M() string { return fmt.Sprint(b) }\n")
		got, err := fixapply.FormatSourceRemoveImports(pkgNames, src)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), `"fmt"`) {
			t.Fatalf("used import removed:\n%s", got)
		}
	})
}

func TestApplyAtomicPerFixAndDedupe(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.go")
	pathB := filepath.Join(dir, "b.go")
	srcA := []byte("package p\n\nimport \"fmt\"\n\nvar x = fmt.Sprint(1)\nvar y = 1\n")
	srcB := []byte("package p\n\nvar z = 1\n")
	if err := os.WriteFile(pathA, srcA, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, srcB, 0o644); err != nil {
		t.Fatal(err)
	}

	idxFmt := bytes.Index(srcA, []byte("fmt.Sprint(1)"))
	fix1 := port.SuggestedFix{
		Message: "replace fmt.Sprint",
		Edits: []port.TextEdit{{
			File:    pathA,
			Start:   idxFmt,
			End:     idxFmt + len("fmt.Sprint(1)"),
			NewText: []byte(`"1"`),
		}},
	}
	dupFix1 := port.SuggestedFix{
		Message: "duplicate from test variant",
		Edits:   fix1.Edits,
	}
	conflictMultiFile := port.SuggestedFix{
		Message: "conflicts on A so B must not be touched",
		Edits: []port.TextEdit{
			{File: pathA, Start: idxFmt, End: idxFmt + len("fmt.Sprint(1)"), NewText: []byte(`"2"`)},
			{File: pathB, Start: bytes.Index(srcB, []byte("1")), End: bytes.Index(srcB, []byte("1")) + 1, NewText: []byte("2")},
		},
	}

	rep, err := fixapply.Apply(fixapply.Input{
		Fixes: []port.SuggestedFix{fix1, dupFix1, conflictMultiFile},
		PkgNames: map[string]map[string]string{
			dir: {"fmt": "fmt"},
		},
		FileHashes: map[string][32]byte{
			pathA: sha256.Sum256(srcA),
			pathB: sha256.Sum256(srcB),
		},
		GeneratedMode: "strict",
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if rep.Applied != 1 || rep.SkippedConflicts != 1 || rep.SkippedGenerated != 0 {
		t.Fatalf("counts = %+v, want Applied=1 SkippedConflicts=1 SkippedGenerated=0", rep)
	}
	if len(rep.Changed) != 1 || rep.Changed[0] != pathA {
		t.Fatalf("Changed = %v, want [%s]", rep.Changed, pathA)
	}
	gotA, _ := os.ReadFile(pathA)
	if strings.Contains(string(gotA), `"fmt"`) || !strings.Contains(string(gotA), `var x = "1"`) {
		t.Fatalf("unexpected a.go:\n%s", gotA)
	}
	gotB, _ := os.ReadFile(pathB)
	if !bytes.Equal(gotB, srcB) {
		t.Fatalf("conflicting multi-file fix modified b.go:\n%s", gotB)
	}
}

func TestApplySkipsGeneratedAndSupportsDiffMode(t *testing.T) {
	dir := t.TempDir()
	genPath := filepath.Join(dir, "gen.go")
	okPath := filepath.Join(dir, "ok.go")
	genSrc := []byte("// Code generated by gen; DO NOT EDIT.\n\npackage p\n\nvar g = 1\n")
	okSrc := []byte("package p\n\nvar x = 1\n")
	if err := os.WriteFile(genPath, genSrc, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(okPath, okSrc, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := fixapply.Apply(fixapply.Input{
		Fixes: []port.SuggestedFix{
			{
				Message: "edit generated",
				Edits:   []port.TextEdit{{File: genPath, Start: len(genSrc) - 2, End: len(genSrc) - 1, NewText: []byte("2")}},
			},
			{
				Message: "edit normal",
				Edits:   []port.TextEdit{{File: okPath, Start: len(okSrc) - 2, End: len(okSrc) - 1, NewText: []byte("2")}},
			},
		},
		GeneratedMode: "strict",
		Diff:          true,
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if rep.Applied != 1 || rep.SkippedGenerated != 1 {
		t.Fatalf("counts = %+v, want Applied=1 SkippedGenerated=1", rep)
	}
	if !strings.Contains(string(rep.Diff), "-var x = 1") || !strings.Contains(string(rep.Diff), "+var x = 2") {
		t.Fatalf("unexpected diff:\n%s", rep.Diff)
	}
	gotOk, _ := os.ReadFile(okPath)
	if !bytes.Equal(gotOk, okSrc) {
		t.Fatalf("Diff mode modified disk file")
	}
}

func TestApplyAbortsOnSHA256Mismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	orig := []byte("package p\n\nvar x = 1\n")
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	staleHash := sha256.Sum256([]byte("package p\n\nvar x = 0\n"))
	_, err := fixapply.Apply(fixapply.Input{
		Fixes: []port.SuggestedFix{{
			Message: "change x",
			Edits:   []port.TextEdit{{File: path, Start: len(orig) - 2, End: len(orig) - 1, NewText: []byte("2")}},
		}},
		FileHashes: map[string][32]byte{path: staleHash},
	})
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("err = %v, want sha256 mismatch", err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, orig) {
		t.Fatalf("file modified despite hash mismatch")
	}
}
