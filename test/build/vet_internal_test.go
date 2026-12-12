package build

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func vetterWithFailingTool(t *testing.T) (*vetter, listed) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("false(1) stands in for a vet tool that fails")
	}
	tool, err := exec.LookPath("false")
	if err != nil {
		t.Fatalf("no false(1) to stand in for a vet tool that fails: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := listed{ImportPath: "example.com/a"}
	l.Dir, l.GoFiles, l.Export = dir, []string{"a.go"}, filepath.Join(dir, "a.a")
	v := &vetter{
		cfg: Vet{Dir: t.TempDir()}, tool: tool, id: "test", goVersion: "go1.27",
		deps: map[string]listed{l.ImportPath: l}, sem: make(chan struct{}, 1), facts: map[string]func() factResult{},
	}
	return v, l
}

func TestAFactsFailureIsReportedAsUnsupportedNeverAsEmptyFacts(t *testing.T) {
	v, _ := vetterWithFailingTool(t)
	got, err := v.factsOf(t.Context(), "example.com/a")
	if !errors.Is(err, ErrUnsupported) || got.file != "" {
		t.Fatalf("facts %+v, err %v: want ErrUnsupported and no facts", got, err)
	}
}

func TestAPackageImportingOneWhoseFactsFailedCannotBeVetted(t *testing.T) {
	v, _ := vetterWithFailingTool(t)
	importer := listed{ImportPath: "example.com/b", Imports: []string{"example.com/a"}}
	importer.Dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(importer.Dir, "b.go"), []byte("package b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	importer.GoFiles = []string{"b.go"}
	v.deps[importer.ImportPath] = importer
	_, _, err := v.vet(t.Context(), importer.ImportPath, nil, false)
	if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "vet facts of example.com/a") {
		t.Fatalf("err %v: want ErrUnsupported naming the dependency", err)
	}
}

func TestACgoPackageIsVetForFactsFromItsCompiledFiles(t *testing.T) {
	v := &vetter{}
	cgo := listed{CgoFiles: []string{"c.go"}}
	if v.skipped(cgo) {
		t.Fatal("a cgo package must contribute facts")
	}
	cgo.Dir, cgo.CompiledGoFiles = "/w/p", []string{"c.cgo1.go", "/cache/_cgo_gotypes.go"}
	if got := vetGoFiles(cgo); len(got) != 2 || got[0] != filepath.Join("/w/p", "c.cgo1.go") || got[1] != "/cache/_cgo_gotypes.go" {
		t.Fatalf("got %v", got)
	}
}

func TestACgoPackageImportsWhatItsGeneratedFilesImportAndNotTheCPseudoPackage(t *testing.T) {
	v := &vetter{deps: map[string]listed{"runtime/cgo": {}, "syscall": {}, "unsafe": {}}}
	l := listed{CgoFiles: []string{"c.go"}, Imports: []string{"C", "fmt", "unsafe"}}
	got := v.vetImports(l)
	want := []string{"fmt", "unsafe", "runtime/cgo", "syscall"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := v.vetImports(listed{Imports: []string{"fmt"}}); !slices.Equal(got, []string{"fmt"}) {
		t.Fatalf("a plain package: got %v", got)
	}
}

func TestACgoPackageNeverImportsItselfForVet(t *testing.T) {
	v := &vetter{deps: map[string]listed{"runtime/cgo": {}, "syscall": {}, "unsafe": {}}}
	l := listed{ImportPath: "runtime/cgo", CgoFiles: []string{"c.go"}, Imports: []string{"C", "unsafe"}}
	if got := v.vetImports(l); slices.Contains(got, "runtime/cgo") {
		t.Fatalf("got %v", got)
	}
}

func TestAnExternalTestVetsAgainstTheCompiledPackageUnderTest(t *testing.T) {
	variant := "example.com/m/p [example.com/m/p.test]"
	v := &vetter{goVersion: "go1.27", deps: map[string]listed{
		variant: {ImportPath: variant, Export: "/go/p.a"},
	}}
	x := listed{ImportPath: "example.com/m/p_test [example.com/m/p.test]", Imports: []string{variant}, ImportMap: map[string]string{"example.com/m/p": variant}}
	cfg, err := v.config(x, x.ImportPath, map[string]string{variant: "/ours/p.a"})
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.PackageFile["example.com/m/p"]; got != "/ours/p.a" {
		t.Fatalf("the external test is vetted against %q, want our compiled package under test", got)
	}
}

func TestAFactsCycleIsAnErrorNotAHang(t *testing.T) {
	v, a := vetterWithFailingTool(t)
	a.Imports = []string{a.ImportPath}
	v.deps[a.ImportPath] = a
	_, err := v.factsOf(t.Context(), a.ImportPath)
	if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "import cycle") {
		t.Fatalf("err %v: want ErrUnsupported naming the cycle", err)
	}
}

func TestAFactsRequestForAnUnlistedPackageIsAnError(t *testing.T) {
	v, _ := vetterWithFailingTool(t)
	_, err := v.factsOf(t.Context(), "example.com/missing")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err %v: want ErrUnsupported", err)
	}
}

func archiveWithID(t *testing.T, id string) string {
	t.Helper()
	path, _ := archive(t, "go object linux amd64 go1.27\nbuild id \""+id+"\"\n", []byte("export"), 0)
	return path
}

func TestADependencyFactsKeyFollowsItsBuildIDAndNeverOpensItsSources(t *testing.T) {
	v, l := vetterWithFailingTool(t)
	l.GoFiles = []string{"gone.go"}
	cfg := vetConfig{ID: l.ImportPath, GoFiles: []string{filepath.Join(l.Dir, "gone.go")}}
	key := func(id string) string {
		t.Helper()
		l.Export = archiveWithID(t, id)
		k, err := v.key(l, cfg, factFlags, true, nil)
		if err != nil {
			t.Fatalf("a dependency with a build id was keyed by its sources: %v", err)
		}
		return k
	}
	if key("one/x") != key("one/y") {
		t.Error("the key follows the content id, which is not the inputs")
	}
	if key("one/x") == key("two/x") {
		t.Error("the key ignores the action id")
	}
}

func TestAPackageUnderVetIsKeyedBySourcesWhateverItsArchiveSays(t *testing.T) {
	v, l := vetterWithFailingTool(t)
	l.Export = archiveWithID(t, "one/x")
	cfg := vetConfig{ID: l.ImportPath, GoFiles: []string{filepath.Join(l.Dir, "a.go")}}
	before, err := v.key(l, cfg, nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.Dir, "a.go"), []byte("package a\n\nvar X = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := v.key(l, cfg, nil, false, nil)
	if err != nil || before == after {
		t.Fatalf("an edit of the package under vet did not move its key: %v", err)
	}
}

func TestAnArchiveWithoutABuildIDFallsBackToTheSources(t *testing.T) {
	v, l := vetterWithFailingTool(t)
	l.Export, _ = archive(t, "go object linux amd64 go1.27\n", []byte("export"), 0)
	cfg := vetConfig{ID: l.ImportPath, GoFiles: []string{filepath.Join(l.Dir, "gone.go")}}
	if _, err := v.key(l, cfg, factFlags, true, nil); err == nil {
		t.Fatal("a dependency without a build id was keyed without reading its sources")
	}
}
