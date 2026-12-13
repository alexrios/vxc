package app_test

import (
	"slices"
	"strings"
	"testing"
)

var learnModule = map[string]string{
	"a/a.go":      "package a\n\nfunc A() int { return 1 }\n\nfunc Hot() int { return 1 }\n\nfunc Cold() int { return 2 }\n\nfunc Pick(hot bool) func() int {\n\tif hot {\n\t\treturn Hot\n\t}\n\treturn Cold\n}\n",
	"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestViaHot(t *testing.T) {\n\tif Pick(true)() != 1 {\n\t\tt.Fatal(\"hot\")\n\t}\n}\n\nfunc TestViaCold(t *testing.T) {\n\tif Pick(false)() != 2 {\n\t\tt.Fatal(\"cold\")\n\t}\n}\n\nfunc TestViaHotAgain(t *testing.T) {\n\tif Pick(true)() != 1 {\n\t\tt.Fatal(\"hot\")\n\t}\n}\n",
}

func learnedRepo(t *testing.T) string {
	t.Helper()
	dir := repo(t)
	write(t, dir, learnModule)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "tests")
	code, out, errOut := run(t, dir, "-learn", "./...")
	if code != 0 || !strings.Contains(out, "vxtest: learned ") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	return dir
}

func changeCold(t *testing.T, dir string) {
	t.Helper()
	write(t, dir, map[string]string{"a/a.go": strings.Replace(learnModule["a/a.go"], "return 2", "return 3", 1)})
}

func TestLearnedCoverageSkipsTheTestsThatNeverRanTheChangedFunction(t *testing.T) {
	dir := learnedRepo(t)
	changeCold(t, dir)
	code, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1")
	if got := ranTests(out); code != 1 || !slices.Equal(got, []string{"TestViaCold"}) {
		t.Fatalf("exit %d, ran %v\n%s\n%s", code, got, out, errOut)
	}
}

func TestLearnedCoverageStillRunsTheTestsAChangedTestFileNames(t *testing.T) {
	dir := learnedRepo(t)
	changeCold(t, dir)
	write(t, dir, map[string]string{"a/a_test.go": strings.Replace(learnModule["a/a_test.go"], "func TestViaHotAgain(t *testing.T) {\n", "func TestViaHotAgain(t *testing.T) {\n\t_ = 0\n", 1)})
	code, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1")
	if got := ranTests(out); code != 1 || !slices.Equal(got, []string{"TestViaCold", "TestViaHotAgain"}) {
		t.Fatalf("exit %d, ran %v\n%s\n%s", code, got, out, errOut)
	}
}

func TestStaticPlanKeepsBothTestsWithoutALearnedMap(t *testing.T) {
	dir := repo(t)
	write(t, dir, learnModule)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "tests")
	changeCold(t, dir)
	_, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1")
	if got := ranTests(out); !slices.Equal(got, []string{"TestViaCold", "TestViaHot", "TestViaHotAgain"}) {
		t.Fatalf("ran %v\n%s\n%s", got, out, errOut)
	}
}

func TestLearnedMapOfAnotherTreeIsNotUsed(t *testing.T) {
	dir := learnedRepo(t)
	write(t, dir, map[string]string{"NOTES.txt": "x\n"})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "notes")
	changeCold(t, dir)
	_, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1")
	if got := ranTests(out); !slices.Equal(got, []string{"TestViaCold", "TestViaHot", "TestViaHotAgain"}) {
		t.Fatalf("ran %v\n%s\n%s", got, out, errOut)
	}
}

func TestLearnedMapOfOtherGoTestFlagsIsNotUsed(t *testing.T) {
	dir := learnedRepo(t)
	changeCold(t, dir)
	_, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1", "-short")
	if got := ranTests(out); !slices.Equal(got, []string{"TestViaCold", "TestViaHot", "TestViaHotAgain"}) {
		t.Fatalf("ran %v\n%s\n%s", got, out, errOut)
	}
}

func TestLearnedCoverageIsNotUsedForAnInitChange(t *testing.T) {
	dir := learnedRepo(t)
	write(t, dir, map[string]string{"a/a.go": learnModule["a/a.go"] + "\nfunc init() {}\n"})
	_, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1")
	if got := ranTests(out); !slices.Contains(got, "TestViaHot") || !slices.Contains(got, "TestViaHotAgain") || !slices.Contains(got, "TestViaCold") {
		t.Fatalf("ran %v\n%s\n%s", got, out, errOut)
	}
}

func TestLearnNeedsACleanWorkTree(t *testing.T) {
	dir := repo(t)
	write(t, dir, learnModule)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "tests")
	changeCold(t, dir)
	code, _, errOut := run(t, dir, "-learn", "./...")
	if code != 2 || !strings.Contains(errOut, "work tree must be clean") {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
}

func TestLearnedCoverageKeepsATestThatMayRunItsOwnCodeInAnotherProcess(t *testing.T) {
	dir := repo(t)
	write(t, dir, learnModule)
	write(t, dir, map[string]string{"a/self_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestSelf(t *testing.T) {\n\tp, _ := os.Executable()\n\t_ = exec.Command(p, \"-test.run=^$\").Run()\n\t_ = Pick(true)\n}\n"})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "tests")
	if code, out, errOut := run(t, dir, "-learn", "./..."); code != 0 || !strings.Contains(out, "vxtest: learned ") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	changeCold(t, dir)
	_, out, errOut := run(t, dir, "-since", "HEAD", "-granularity", "test", "./...", "--", "-v", "-count=1")
	if got := ranTests(out); !slices.Contains(got, "TestSelf") || slices.Contains(got, "TestViaHot") {
		t.Fatalf("ran %v\n%s\n%s", got, out, errOut)
	}
}
