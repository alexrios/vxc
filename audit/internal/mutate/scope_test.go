package mutate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

const keySource = `package demo

func First() int { return 1 }

func Second() int { return 2 }
`

func keysByName(t *testing.T, src string) map[string]string {
	t.Helper()
	rw, err := rewriteSource("example.com/demo", "demo.go", []byte(src), 1, extremeOnly)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for _, s := range rw.Sites {
		keys[s.Function] = s.Key
	}
	return keys
}

func TestKeysAreStable(t *testing.T) {
	base := keysByName(t, keySource)
	if len(base["First"]) != 16 || base["First"] == base["Second"] {
		t.Fatalf("keys = %v", base)
	}
	moved := keysByName(t, "package demo\n\n\n\nfunc Second() int { return 2 }\n\n// note\nfunc First() int { return 1 }\n")
	if moved["First"] != base["First"] || moved["Second"] != base["Second"] {
		t.Errorf("moving code changed keys: %v vs %v", moved, base)
	}
	edited := keysByName(t, strings.Replace(keySource, "return 1", "return 3", 1))
	if edited["First"] == base["First"] || edited["Second"] != base["Second"] {
		t.Errorf("editing First: %v vs %v", edited, base)
	}
}

func TestParseDiffRanges(t *testing.T) {
	diff := `diff --git a/a.go b/a.go
index 1..2 100644
--- a/a.go
+++ b/a.go
@@ -3 +3,2 @@ func X()
+x
+y
@@ -10,2 +11,0 @@
-gone
-gone
@@ -20,0 +22 @@
+z
diff --git a/old.go b/old.go
deleted file mode 100644
--- a/old.go
+++ /dev/null
@@ -1,3 +0,0 @@
-package old
diff --git a/sub/b.go b/sub/b.go
--- a/sub/b.go
+++ b/sub/b.go
@@ -1 +1 @@
-a
+b
`
	got := parseDiffRanges(diff)
	want := changeSet{
		"a.go":     {{Start: 3, End: 4}, {Start: 11, End: 12}, {Start: 22, End: 22}},
		"sub/b.go": {{Start: 1, End: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ranges = %v, want %v", got, want)
	}
	if !got.touches("a.go", 4, 9) || got.touches("a.go", 5, 10) || got.touches("c.go", 1, 99) {
		t.Errorf("touches wrong: %v", got)
	}
}

func loadSample(t *testing.T, root string) []golist.Package {
	t.Helper()
	t.Setenv("GOWORK", "off")
	pkgs, err := golist.Load(context.Background(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	return pkgs
}

func statusByFunction(res *report.Mutation) map[string]report.Status {
	out := map[string]report.Status{}
	for _, m := range res.Mutants {
		out[m.Function] = m.Status
	}
	return out
}

func TestCacheAndFix(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, err := filepath.Abs("testdata/sample")
	if err != nil {
		t.Fatal(err)
	}
	pkgs := loadSample(t, root)
	ctx := context.Background()
	cache := t.TempDir()
	opts := Options{Root: root, Jobs: 2, Selection: "cover", CacheDir: cache}

	start := time.Now()
	first, err := Run(ctx, opts, pkgs)
	t.Logf("first run wall: %s", time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	second, err := Run(ctx, opts, pkgs)
	t.Logf("cached run wall: %s", time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	matrix, err := Run(ctx, Options{Root: root, Jobs: 2, Selection: "cover", Matrix: true}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(statusByFunction(first), statusByFunction(matrix)) {
		t.Errorf("early kill changed verdicts: %v vs %v", statusByFunction(first), statusByFunction(matrix))
	}
	assertCached(t, first, second)
	assertClampFix(t, first)
}

func assertCached(t *testing.T, first, second *report.Mutation) {
	t.Helper()
	if first.CacheHits != 0 || second.CacheHits != len(second.Mutants) || len(second.Mutants) != 3 {
		t.Errorf("cache hits = %d/%d, mutants = %d", first.CacheHits, second.CacheHits, len(second.Mutants))
	}
	if second.Packages[0].Builds != 0 || second.Packages[0].Executions != 0 {
		t.Errorf("cached run built or executed: %+v", second.Packages[0])
	}
	for i := range second.Mutants {
		got, want := second.Mutants[i], first.Mutants[i]
		if !got.Cached || want.Cached {
			t.Errorf("cached flags: %+v / %+v", got, want)
		}
		got.Cached, got.RunMS, want.RunMS = false, 0, 0
		if !reflect.DeepEqual(got, want) {
			t.Errorf("mutant differs:\n%+v\n%+v\n%+v\n%+v", got, want, got.Fix, want.Fix)
		}
	}
	if len(second.Tests) != len(first.Tests) {
		t.Errorf("tests = %d, want %d", len(second.Tests), len(first.Tests))
	}
}

func assertClampFix(t *testing.T, res *report.Mutation) {
	t.Helper()
	for _, m := range res.Mutants {
		if m.Function != "Clamp" {
			if m.Fix != nil && (m.Status != report.NotCovered || m.Fix.SuggestedTest == "") {
				t.Errorf("%s has a fix but is %s", m.Function, m.Status)
			}
			continue
		}
		if m.Fix == nil || m.Key == "" {
			t.Fatalf("Clamp mutant = %+v", m)
		}
		if !strings.HasPrefix(m.Fix.Explanation, "Clamp can return zero values (or do nothing) and every covering test still passes") {
			t.Errorf("explanation = %q", m.Fix.Explanation)
		}
		for _, part := range []string{"Clamp", "sample.go:7", "TestClamp"} {
			if !strings.Contains(m.Fix.Prompt, part) {
				t.Errorf("prompt lacks %q: %s", part, m.Fix.Prompt)
			}
		}
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func copyFixture(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	for _, name := range []string{"go.mod", "sample.go", "sample_test.go"} {
		data, err := os.ReadFile(filepath.Join("testdata", "sample", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func TestDiffMode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git missing")
	}
	root := copyFixture(t)
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "fixture")
	pkgs := loadSample(t, root)
	opts := Options{Root: root, Jobs: 2, Selection: "cover", Since: "HEAD"}

	unchanged, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	pr := unchanged.Packages[0]
	if pr.Skipped != "unchanged since HEAD" || pr.Builds != 0 || len(unchanged.Mutants) != 0 || unchanged.Since != "HEAD" {
		t.Errorf("clean tree: %+v since=%q", pr, unchanged.Since)
	}

	edit(t, filepath.Join(root, "sample.go"), "return lo\n", "return lo + 0\n")
	changed, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := statusByFunction(changed); !reflect.DeepEqual(got, map[string]report.Status{"Clamp": report.Survived}) {
		t.Errorf("source edit mutated %v", got)
	}

	gitIn(t, root, "checkout", "-q", "--", "sample.go")
	edit(t, filepath.Join(root, "sample_test.go"), "func TestClamp(t *testing.T) {\n", "func TestClamp(t *testing.T) {\n\tt.Parallel()\n")
	viaTest, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := statusByFunction(viaTest); !reflect.DeepEqual(got, map[string]report.Status{"Add": report.Killed, "Clamp": report.Survived}) {
		t.Errorf("test edit mutated %v", got)
	}
}

func edit(t *testing.T, path, old, repl string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s lacks %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, repl, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
