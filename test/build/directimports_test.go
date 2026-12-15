package build_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/build"
)

var indirect = fixture{goVersion: "1.27", files: map[string]string{
	"r/r.go":      "package r\n\ntype T struct{ N int }\n\nfunc Small() int { return 1 }\n\nconst C = 1\n\nfunc Unseen() int { return 1 }\n",
	"q/q.go":      "package q\n\nimport \"example.com/m/r\"\n\nfunc New() r.T { return r.T{N: 5} }\n\nfunc Small() int { return r.Small() }\n\nconst C = r.C\n\nfunc Keep() int { return hidden() }\n\n//go:noinline\nfunc hidden() int { return r.Unseen() }\n",
	"p/p.go":      "package p\n\nimport \"example.com/m/q\"\n\nfunc N() any { return q.New().N }\n\nfunc Small() int { return q.Small() }\n\nconst C = q.C\n\nfunc Keep() int { return q.Keep() }\n",
	"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestAll(t *testing.T) { t.Logf(\"saw %T %v %d %d %d\", N(), N(), Small(), C, Keep()) }\n",
}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}

func archives(t *testing.T, work, pkg string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(work, pkg+".importcfg"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		name, file, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "packagefile "), "=")
		out[name] = file
	}
	return out
}

func buildIn(t *testing.T, dir, work string, objs *build.Objects) string {
	t.Helper()
	environ := env(t)
	pkg := fixturePackage(indirect, dir)
	b, err := build.ResolveScheduled(t.Context(), pkg.Dir, environ, build.Instrument{}, []build.Package{pkg}, objs)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	bin := filepath.Join(t.TempDir(), "p.test")
	if err := build.Build(t.Context(), build.Request{Package: pkg, Binary: bin, Work: work, Env: environ, Batch: b, Objects: objs}); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestACompileOfTheTestedPackageIsGivenItsDirectImports(t *testing.T) {
	dir, work := setup(t, indirect), t.TempDir()
	buildIn(t, dir, work, build.NewObjects(t.TempDir(), time.Now))
	for pkg, want := range map[string]int{"example_com_m_p": 2, "main": 4} {
		if got := archives(t, work, pkg); len(got) != want {
			t.Errorf("the compile of %s got %d archives, want %d: %v", pkg, len(got), want, got)
		}
	}
	if linked := archives(t, work, "link"); len(linked) < 20 || linked["example.com/m/r"] == "" {
		t.Errorf("the linker got %d archives, want the closure with r", len(linked))
	}
}

func TestAnIndirectImportDecidesTheArchiveOfTheTestedPackageWhenItsExportDataReachesIt(t *testing.T) {
	dir, cache := setup(t, indirect), t.TempDir()
	source := indirect.files["r/r.go"]
	var last os.FileInfo
	for _, step := range []struct {
		name, old, new, saw string
		same                bool
	}{
		{"as it is", "", "", "saw int 5 1 1 1", false},
		{"the type of a field", "N int", "N int8", "saw int8 5 1 1 1", false},
		{"the body of an inlined function", "Small() int { return 1 }", "Small() int { return 7 }", "saw int 5 7 1 1", false},
		{"a constant", "C = 1", "C = 8", "saw int 5 1 8 1", false},
		{"back", "", "", "saw int 5 1 1 1", false},
		{"a function no export data names", "Unseen() int { return 1 }", "Unseen() int { return 9 }", "saw int 5 1 1 9", true},
	} {
		if err := os.WriteFile(filepath.Join(dir, "r", "r.go"), []byte(strings.Replace(source, step.old, step.new, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		work := t.TempDir()
		bin := buildIn(t, dir, work, build.NewObjects(cache, time.Now))
		if _, out := runBinary(t, bin, filepath.Join(dir, "p"), "-test.v=true"); !strings.Contains(out, step.saw) {
			t.Fatalf("%s: want %q, the binary printed:\n%s", step.name, step.saw, out)
		}
		now, err := os.Stat(filepath.Join(work, "example_com_m_p.a"))
		if err != nil {
			t.Fatal(err)
		}
		if same := last != nil && os.SameFile(last, now); same != step.same {
			t.Fatalf("%s: the kept archive of the step before was taken: %v, want %v", step.name, same, step.same)
		}
		if step.same {
			fresh := t.TempDir()
			buildIn(t, dir, fresh, build.NewObjects(t.TempDir(), time.Now))
			if !bytes.Equal(archiveOf(t, work), archiveOf(t, fresh)) {
				t.Fatalf("%s: the archive from the cache is not the one a compile makes now", step.name)
			}
		}
		last = now
	}
}

func archiveOf(t *testing.T, work string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(work, "example_com_m_p.a"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
