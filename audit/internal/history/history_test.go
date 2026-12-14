package history

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const cannedDiff = "@@@" + "1111111111111111111111111111111111111111" + "\x00fix: off by one\n" +
	"diff --git a/pkg/x_test.go b/pkg/x_test.go\n" +
	"--- a/pkg/x_test.go\n" +
	"+++ b/pkg/x_test.go\n" +
	"@@ -10,0 +11,4 @@ func TestOld(t *testing.T) {\n" +
	"+func TestRegression(t *testing.T) {\n" +
	"+\tt.Fatal(\"off by one\")\n" +
	"+}\n" +
	"+\n" +
	"@@ -3 +3 @@ func TestEdited(t *testing.T) {\n" +
	"-\told()\n" +
	"+\tnew()\n" +
	"@@@" + "2222222222222222222222222222222222222222" + "\x00test: add helpers\n" +
	"diff --git a/sub/h_test.go b/sub/h_test.go\n" +
	"+++ b/sub/h_test.go\n" +
	"@@ -0,0 +1,2 @@\n" +
	"+func FuzzParse(f *testing.F) {\n" +
	"+func helper() {}\n"

func TestParseHunksFindsAddedAndModifiedTests(t *testing.T) {
	got := parseHunks(cannedDiff)
	want := []hit{
		{commit: strings.Repeat("1", 40), subject: "fix: off by one", file: "pkg/x_test.go", name: "TestRegression", added: true},
		{commit: strings.Repeat("1", 40), subject: "fix: off by one", file: "pkg/x_test.go", name: "TestEdited"},
		{commit: strings.Repeat("2", 40), subject: "test: add helpers", file: "sub/h_test.go", name: "FuzzParse", added: true},
	}
	if len(got) != len(want) {
		t.Fatalf("parseHunks = %+v, want %d hits", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("hit %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseHunksDoesNotBlameInsertedTopLevelTestOnSibling(t *testing.T) {
	text := "@@@" + strings.Repeat("3", 40) + "\x00fix: x\n" +
		"+++ b/a_test.go\n" +
		"@@ -4,0 +5,3 @@ func TestSibling(t *testing.T) {\n" +
		"+func TestNew(t *testing.T) {}\n"
	got := parseHunks(text)
	if len(got) != 1 || got[0].name != "TestNew" {
		t.Fatalf("parseHunks = %+v, want only TestNew", got)
	}
}

func logText(entries ...string) string {
	return strings.Join(entries, "\n")
}

func logEntryText(sha, parents, subject string, files ...string) string {
	return sha + "\x00" + parents + "\x00" + subject + "\n" + strings.Join(files, "\n") + "\n"
}

func TestSelectFixesNeedsBehaviourFixWithSourceAndTest(t *testing.T) {
	text := logText(
		logEntryText("aaa", "p", "fix: panic on nil", "3\t1\tmain.go", "5\t0\tmain_test.go"),
		logEntryText("bbb", "p", "feat: new flag", "9\t0\tmain.go", "5\t0\tmain_test.go"),
		logEntryText("ccc", "p", "fix: docs only", "1\t1\tREADME.md"),
		logEntryText("ddd", "p", "refactor", "3\t1\tmain.go"),
		logEntryText("eee", "p", "test: more", "5\t0\tmain_test.go"),
		logEntryText("fff", "p", "fix typo in error text", "9\t0\tmain.go", "3\t0\tmain_test.go"),
		logEntryText("ggg", "p", "Merge pull request #12 from x/y", "9\t0\tmain.go", "3\t0\tmain_test.go"),
	)
	got := selectFixes(parseLog(text))
	if len(got) != 1 || got["aaa"] != bySubject {
		t.Fatalf("selected = %v, want only aaa by subject", got)
	}
}

func TestSelectFixesIgnoresRootCommitOfAShallowClone(t *testing.T) {
	text := logText(
		logEntryText("root", "", "fix: validate Level before opening sinks", "400\t0\tmain.go", "900\t0\tmain_test.go"),
		logEntryText("kid", "root", "fix: off by one", "1\t1\tmain.go", "5\t0\tmain_test.go"),
	)
	got := selectFixes(parseLog(text))
	if _, ok := got["root"]; ok || got["kid"] != bySubject {
		t.Fatalf("selected = %v, want only kid", got)
	}
}

func TestIsBehaviourFixLetsABugWordOutweighAToolingWord(t *testing.T) {
	cases := map[string]bool{
		"fix: resolve deadlock when formatting triggers reentrant logging": true,
		"fix a panic in the comment parser":                                true,
		"fix formatting of the changelog":                                  false,
		"fix typo in error text":                                           false,
		"add lint config":                                                  false,
		"Convert to time.Time before asserting in isNeField":               false,
	}
	for subject, want := range cases {
		if got := isBehaviourFix(subject); got != want {
			t.Errorf("isBehaviourFix(%q) = %v, want %v", subject, got, want)
		}
	}
}

func TestSelectFixesKeepsSmallSourceEditsWithoutAFixSubject(t *testing.T) {
	text := logText(
		logEntryText("aaa", "p", "CheckWriteHook: Don't allow Noop action", "12\t3\tlogger.go", "11\t0\tlogger_test.go"),
		logEntryText("bbb", "p", "Add the Foo option", "40\t0\tfoo.go", "11\t0\tfoo_test.go"),
		logEntryText("ccc", "p", "Rework the encoder", "90\t80\tenc.go", "11\t0\tenc_test.go"),
	)
	got := selectFixes(parseLog(text))
	if len(got) != 1 || got["aaa"] != byShape {
		t.Fatalf("selected = %v, want only aaa by shape", got)
	}
}

func TestAdmittedPinsAShapedCommitOnlyWhenItAddsFewTests(t *testing.T) {
	one := []hit{{commit: "aaa", name: "TestNew", added: true}, {commit: "aaa", name: "TestEdited"}}
	many := []hit{{commit: "bbb", name: "TestA", added: true}, {commit: "bbb", name: "TestB", added: true}, {commit: "bbb", name: "TestC", added: true}}
	editOnly := []hit{{commit: "ccc", name: "TestEdited"}}
	selected := map[string]fixKind{"aaa": byShape, "bbb": byShape, "ccc": byShape, "ddd": bySubject}
	got := admitted(slices.Concat(one, many, editOnly, []hit{{commit: "ddd", name: "TestFix"}}), selected)
	var names []string
	for _, h := range got {
		names = append(names, h.name)
	}
	if !slices.Equal(names, []string{"TestNew", "TestEdited", "TestFix"}) {
		t.Fatalf("admitted = %v", names)
	}
}

func TestPinnedOutsideRepositoryIsEmpty(t *testing.T) {
	pins, err := Pinned(context.Background(), t.TempDir(), 100)
	if err != nil {
		t.Fatalf("Pinned: %v", err)
	}
	if len(pins) != 0 {
		t.Fatalf("Pinned = %v, want empty", pins)
	}
}

func TestPinnedFindsRegressionTestOfFixCommit(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	write(t, dir, "lib.go", "package lib\n")
	runGit(t, dir, "add", ".")
	commit(t, dir, "init")
	write(t, dir, "lib_test.go", "package lib\n\nimport \"testing\"\n\nfunc TestPlain(t *testing.T) {}\n")
	runGit(t, dir, "add", ".")
	commit(t, dir, "test: plain")
	write(t, dir, "lib.go", "package lib\n\nfunc One() int { return 1 }\n")
	write(t, dir, "lib_test.go", "package lib\n\nimport \"testing\"\n\nfunc TestPlain(t *testing.T) {}\n\nfunc TestRegression(t *testing.T) {}\n")
	runGit(t, dir, "add", ".")
	commit(t, dir, "fix: off by one")

	pins, err := Pinned(context.Background(), dir, 10)
	if err != nil {
		t.Fatalf("Pinned: %v", err)
	}
	pin, ok := pins[Key(".", "TestRegression")]
	if !ok || pin.Subject != "fix: off by one" {
		t.Fatalf("pins = %v, want TestRegression pinned to the fix", pins)
	}
	if _, ok := pins[Key(".", "TestPlain")]; ok {
		t.Fatalf("TestPlain pinned by a commit that is neither a fix nor touches source: %v", pins)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func commit(t *testing.T, dir, subject string) {
	t.Helper()
	runGit(t, dir, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", subject)
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPinnedIgnoresTheRootCommitOfAShallowHistory(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	write(t, dir, "lib.go", "package lib\n")
	write(t, dir, "lib_test.go", "package lib\n\nimport \"testing\"\n\nfunc TestEverything(t *testing.T) {}\n")
	runGit(t, dir, "add", ".")
	commit(t, dir, "fix: validate input")

	pins, err := Pinned(t.Context(), dir, 10)
	if err != nil {
		t.Fatalf("Pinned: %v", err)
	}
	if len(pins) != 0 {
		t.Fatalf("pins = %v, want none from a root commit", pins)
	}
}

func TestAdmittedIgnoresASweepOfManyTests(t *testing.T) {
	var sweep []hit
	for i := range maxFixHits + 1 {
		sweep = append(sweep, hit{commit: "aaa", name: "Test" + strings.Repeat("x", i+1)})
	}
	if got := admitted(sweep, map[string]fixKind{"aaa": bySubject}); len(got) != 0 {
		t.Fatalf("admitted = %d hits, want none from a sweep", len(got))
	}
	if got := admitted(sweep[:maxFixHits], map[string]fixKind{"aaa": bySubject}); len(got) != maxFixHits {
		t.Fatalf("admitted = %d hits, want %d", len(got), maxFixHits)
	}
}
