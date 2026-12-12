package app_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/app"
)

var module = map[string]string{
	"go.mod":         "module example.com/m\n\ngo 1.22\n",
	"a/a.go":         "package a\n\nfunc A() int { return 1 }\n",
	"a/a_test.go":    "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	"b/b.go":         "package b\n\nimport \"example.com/m/a\"\n\nfunc B() int { return a.A() }\n",
	"b/b_test.go":    "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {\n\tif B() != 1 {\n\t\tt.Fatal(\"B\")\n\t}\n}\n",
	"c/c.go":         "package c\n",
	"c/c_test.go":    "package c\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {}\n",
	"docs/readme.md": "docs\n",
}

func env(t *testing.T) {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("VXTEST_CACHE", t.TempDir())
	t.Setenv("VXTEST_OBJECT_CACHE", t.TempDir())
	t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func repo(t *testing.T) string {
	t.Helper()
	env(t)
	dir := t.TempDir()
	write(t, dir, module)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func run(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := app.Test(t.Context(), dir, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func lines(s string) []string {
	return strings.Fields(s)
}

func TestNoGitFallsBackToEveryPackageWithAWarning(t *testing.T) {
	env(t)
	dir := t.TempDir()
	write(t, dir, module)
	code, out, errOut := run(t, dir, "-dry-run")
	if code != 0 || !slices.Equal(lines(out), []string{"./..."}) || !strings.Contains(errOut, "warning: not a git work tree") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestMissingBaseFallsBackToEveryPackage(t *testing.T) {
	dir := repo(t)
	code, out, errOut := run(t, dir, "-dry-run")
	if code != 0 || !slices.Equal(lines(out), []string{"./..."}) || !strings.Contains(errOut, "no merge base with origin/main") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestShallowCloneWithoutBaseFallsBack(t *testing.T) {
	src := repo(t)
	write(t, src, map[string]string{"c/c.go": "package c\n\nconst X = 1\n"})
	git(t, src, "commit", "-qam", "two")
	dir := filepath.Join(t.TempDir(), "clone")
	git(t, filepath.Dir(dir), "clone", "-q", "--depth", "1", "file://"+src, dir)
	code, out, errOut := run(t, dir, "-dry-run", "-since", "HEAD~1")
	if code != 0 || !slices.Equal(lines(out), []string{"./..."}) || !strings.Contains(errOut, "unknown revision HEAD~1") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestDirtyTreeAndUntrackedFilesAreChanges(t *testing.T) {
	dir := repo(t)
	git(t, dir, "branch", "base")
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc A() int { return 1 + 0 }\n", "c/new.txt": "x\n"})
	code, out, errOut := run(t, dir, "-dry-run", "-explain", "-base", "base")
	want := []string{"example.com/m/a", "example.com/m/b", "example.com/m/c"}
	if code != 0 || !slices.Equal(lines(out), want) {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if !strings.Contains(errOut, "3 of 3 packages selected against base") || !strings.Contains(errOut, "example.com/m/b  go a/a.go via example.com/m/a") {
		t.Fatalf("summary %q", errOut)
	}
}

func TestRenamedFileSelectsOldAndNewOwners(t *testing.T) {
	dir := repo(t)
	git(t, dir, "mv", "c/c.go", "a/moved.go")
	write(t, dir, map[string]string{"a/moved.go": "package a\n"})
	code, out, errOut := run(t, dir, "-dry-run", "-since", "HEAD")
	want := []string{"example.com/m/a", "example.com/m/b", "example.com/m/c"}
	if code != 0 || !slices.Equal(lines(out), want) {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestDryRunJSON(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"c/c_test.go": "package c\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) { t.Log(1) }\n"})
	code, out, _ := run(t, dir, "-dry-run", "-format", "json", "-since", "HEAD")
	var plan app.Plan
	if err := json.Unmarshal([]byte(out), &plan); err != nil || code != 0 {
		t.Fatalf("code %d: %v\n%s", code, err, out)
	}
	if plan.Result.All || len(plan.Result.Selected) != 1 || plan.Result.Selected[0].Package != "example.com/m/c" || plan.Result.Total != 3 || plan.Result.Selected[0].Trigger.Class != "test" {
		t.Fatalf("plan %+v", plan)
	}
}

func TestExitCodeAndJSONPassThrough(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc A() int { return 2 }\n"})
	code, out, errOut := run(t, dir, "-since", "HEAD", "--", "-json", "-count=1")
	if code != 1 {
		t.Fatalf("code %d, want go test's 1\n%s\n%s", code, out, errOut)
	}
	pkgs := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		var ev struct{ Action, Package, Test string }
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			t.Fatalf("stdout is not go test -json: %q", sc.Text())
		}
		if ev.Test == "" && (ev.Action == "pass" || ev.Action == "fail") {
			pkgs[ev.Package] = ev.Action
		}
	}
	want := map[string]string{"example.com/m/a": "pass", "example.com/m/b": "fail"}
	if len(pkgs) != 2 || pkgs["example.com/m/a"] != want["example.com/m/a"] || pkgs["example.com/m/b"] != want["example.com/m/b"] {
		t.Fatalf("packages %v, want %v", pkgs, want)
	}
}

func TestNothingSelectedRunsNothing(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"docs/readme.md": "more\n"})
	code, out, errOut := run(t, dir, "-since", "HEAD", "-ignore", "docs/**")
	if code != 0 || out != "" || !strings.Contains(errOut, "0 of 3 packages selected") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestOutsideAllRunsEverythingOnAnOutsideFile(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"docs/readme.md": "more\n"})
	code, out, errOut := run(t, dir, "-since", "HEAD", "-outside", "all", "--", "-count=1")
	if code != 0 || strings.Count(out, "ok ") != 3 || !strings.Contains(errOut, "every package against HEAD") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestAllRunsEveryPackageWithoutGit(t *testing.T) {
	env(t)
	dir := t.TempDir()
	write(t, dir, module)
	code, out, errOut := run(t, dir, "-all", "--", "-count=1", "-run", "TestA")
	if code != 0 || strings.Count(out, "ok ") != 3 || strings.Count(errOut, "\n") != 1 || !strings.HasPrefix(errOut, "vxtest: ") || !strings.Contains(errOut, " cpu: select ") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestTagsFromGoTestFlagsReachTheLoad(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"c/only_test.go": "//go:build special\n\npackage c\n\nimport _ \"example.com/m/a\"\n"})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "tagged")
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc A() int { return 1 }\n\nconst Y = 2\n"})
	_, plain, _ := run(t, dir, "-dry-run", "-since", "HEAD")
	_, tagged, _ := run(t, dir, "-dry-run", "-since", "HEAD", "--", "-tags", "special")
	if slices.Contains(lines(plain), "example.com/m/c") || !slices.Contains(lines(tagged), "example.com/m/c") {
		t.Fatalf("plain %q tagged %q", plain, tagged)
	}
}

func TestRaceAddsTheRaceTagToTheLoad(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"c/race_test.go": "//go:build race\n\npackage c\n\nimport _ \"example.com/m/a\"\n"})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "race")
	write(t, dir, map[string]string{"a/a.go": "package a\n\nfunc A() int { return 1 }\n\nconst Z = 3\n"})
	_, plain, _ := run(t, dir, "-dry-run", "-since", "HEAD")
	_, raced, _ := run(t, dir, "-dry-run", "-since", "HEAD", "--", "-race")
	if slices.Contains(lines(plain), "example.com/m/c") || !slices.Contains(lines(raced), "example.com/m/c") {
		t.Fatalf("plain %q race %q", plain, raced)
	}
}

func TestOutsideFileReadByATestSelectsThatTest(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"c/read_test.go": "package c\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n)\n\nvar _, _ = os.ReadFile(filepath.Join(\"..\", \"docs\", \"readme.md\"))\n"})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "reader")
	write(t, dir, map[string]string{"docs/readme.md": "changed\n"})
	if code, out, errOut := run(t, dir, "-all"); code != 0 {
		t.Fatalf("recording run: code %d out %q err %q", code, out, errOut)
	}
	code, out, errOut := run(t, dir, "-dry-run", "-since", "HEAD")
	if code != 0 || !slices.Equal(lines(out), []string{"example.com/m/c"}) {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestRequireBumpSelectsOnlyItsImporters(t *testing.T) {
	env(t)
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v1.0.0\n\nreplace example.com/dep => ./dep\n",
		"dep/go.mod":  "module example.com/dep\n\ngo 1.22\n",
		"dep/dep.go":  "package dep\n",
		"a/a.go":      "package a\n\nimport _ \"example.com/dep\"\n",
		"a/a_test.go": "package a\n",
		"b/b.go":      "package b\n",
		"b/b_test.go": "package b\n",
	})
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "base")
	if code, out, errOut := run(t, dir, "-all"); code != 0 {
		t.Fatalf("recording run: code %d out %q err %q", code, out, errOut)
	}
	write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v1.1.0\n\nreplace example.com/dep => ./dep\n"})
	code, out, errOut := run(t, dir, "-dry-run", "-explain", "-since", "HEAD")
	if code != 0 || !slices.Equal(lines(out), []string{"example.com/m/a"}) || !strings.Contains(errOut, "require go.mod") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestUsageErrors(t *testing.T) {
	env(t)
	for _, args := range [][]string{{"-format", "xml"}, {"-outside", "some"}} {
		if code, _, _ := run(t, t.TempDir(), args...); code != 2 {
			t.Errorf("%v: code %d, want 2", args, code)
		}
	}
}

func TestAnUnknownFlagReachesGoTestAndExitsOneAsGoTestDoes(t *testing.T) {
	dir := repo(t)
	for _, args := range [][]string{{"-all", "./a", "-nope"}, {"-all", "./a", "-nope", "x"}, {"-all", "./a", "-nope=1"}} {
		code, out, errOut := run(t, dir, args...)
		if code != 1 || !strings.Contains(out+errOut, "flag provided but not defined: -nope") {
			t.Errorf("%v: code %d out %q err %q", args, code, out, errOut)
		}
	}
}

func TestTraceBeforeTheDoubleDashSaysItIsVxtestsOwn(t *testing.T) {
	dir := repo(t)
	_, _, errOut := run(t, dir, "-dry-run", "-trace", filepath.Join(t.TempDir(), "t.json"))
	if !strings.Contains(errOut, "-trace writes vxtest's phase trace") {
		t.Fatalf("err %q", errOut)
	}
}

func TestARelativeCacheIsRejectedOnceAsGoRejectsARelativeGOCACHE(t *testing.T) {
	dir := repo(t)
	for _, step := range []struct {
		env  string
		args []string
	}{{"../c", []string{"-all", "./..."}}, {"../c", []string{"-all", "-no-cache", "./..."}}, {"", []string{"-all", "-cache", "c", "./..."}}} {
		if step.env != "" {
			t.Setenv("VXTEST_CACHE", step.env)
		}
		code, out, errOut := run(t, dir, step.args...)
		if code != 2 || out != "" || strings.Count(errOut, "is not an absolute path") != 1 {
			t.Errorf("%v: code %d out %q err %q", step, code, out, errOut)
		}
	}
}
