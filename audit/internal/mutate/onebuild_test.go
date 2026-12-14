package mutate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestBuildArgsOneBuildCarriesOverlayAndCoverTogether(t *testing.T) {
	m := &modRun{opts: Options{Selection: "cover", OneBuild: true}, overlay: "o.json", coverpkg: "a,b"}
	got := m.buildArgs()
	for _, want := range []string{"-overlay", "o.json", "-cover", "-covermode=set", "-coverpkg=a,b"} {
		if !slices.Contains(got, want) {
			t.Fatalf("one build args %v miss %q", got, want)
		}
	}
	m.opts.OneBuild = false
	if slices.Contains(m.buildArgs(), "-cover") {
		t.Fatalf("two build args must keep the schemata build free of coverage: %v", m.buildArgs())
	}
}

func TestCoverBinaryIsTheMutationBinaryInOneBuild(t *testing.T) {
	p := &pkgRun{opts: Options{OneBuild: true}, mutBinary: "/x/mut/p.test"}
	if p.coverBinary() != p.mutBinary {
		t.Fatalf("cover binary %q is not the mutation binary", p.coverBinary())
	}
}

func TestOriginalBlocksLeavesUnmappedFilesAlone(t *testing.T) {
	m := &modRun{}
	in := []block{{File: "p/a.go", StartLine: 3, StartCol: 2, EndLine: 4, EndCol: 5, Count: 1}}
	if got := m.originalBlocks(in); got[0] != in[0] {
		t.Fatalf("unmapped block changed: %+v", got[0])
	}
}

func TestOneBuildIsRefusedBecauseTheCoverToolIgnoresTheOverlay(t *testing.T) {
	_, err := Run(t.Context(), Options{Selection: "cover", OneBuild: true}, nil)
	if !errors.Is(err, ErrOneBuildUnsupported) {
		t.Fatalf("err = %v, want ErrOneBuildUnsupported", err)
	}
}

func TestTheCoverToolReadsTheOriginalSourceNotTheOverlay(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	dir := t.TempDir()
	repl := filepath.Join(t.TempDir(), "repl.go")
	files := map[string]string{
		"go.mod":       "module ov\n\ngo 1.22\n",
		"a.go":         "package ov\n\nfunc A() int { return 1 }\n",
		"a_test.go":    "package ov\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 2 {\n\t\tt.Fatal(A())\n\t}\n}\n",
		"overlay.json": `{"Replace":{"` + filepath.Join(dir, "a.go") + `":"` + repl + `"}}`,
	}
	if err := os.WriteFile(repl, []byte("package ov\n\nfunc A() int { return 2 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(extra ...string) error {
		cmd := exec.Command("go", append([]string{"test", "-count=1", "-overlay", filepath.Join(dir, "overlay.json")}, append(extra, ".")...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		return cmd.Run()
	}
	if err := run(); err != nil {
		t.Fatalf("without -cover the overlay replaces a.go: %v", err)
	}
	if err := run("-cover"); err == nil {
		t.Skip("this toolchain honours the overlay under -cover: -one-build can be enabled again")
	}
}
