package app_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestChangingABuildEnvironmentVariableMissesTheKeptBinary(t *testing.T) {
	for _, c := range []struct{ name, before, after string }{
		{"GOFIPS140", "off", "latest"},
		{"GOTOOLCHAIN", "local", "auto"},
		{"GOEXPERIMENT", "", "newinliner"},
		{"GODEBUG", "", "panicnil=1"},
		{"CGO_ENABLED", "1", "0"},
		{"CGO_CFLAGS", "-O1", "-O2"},
		{"CC", "cc-a", "cc-b"},
		{"AR", "ar-a", "ar-b"},
		{"GO_EXTLINK_ENABLED", "0", "1"},
		{"GOCOMPILEDEBUG", "", "inlfuncswithclosures=1"},
		{"GOFLAGS", "-trimpath", "-trimpath -buildvcs=false"},
	} {
		t.Run(c.name, func(t *testing.T) {
			env(t)
			dir := coverRepo(t, map[string]string{
				"go.mod":      "module example.com/m\n\ngo 1.24\n",
				"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() == 1 {\n\t\tt.Fatal(\"fails so it is never result cached\")\n\t}\n}\n",
			})
			cache := t.TempDir()
			args := []string{"-all", "-build", "native", "-cache", cache, "./..."}
			t.Setenv(c.name, c.before)
			if code, out, errOut := run(t, dir, args...); code != 1 {
				t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
			}
			code, out, errOut := run(t, dir, args...)
			if code != 1 || !linkedNothing.MatchString(errOut) {
				t.Fatalf("an unchanged run must reuse the kept binary: code %d out %q err %q", code, out, errOut)
			}
			t.Setenv(c.name, c.after)
			code, out, errOut = run(t, dir, args...)
			if code != 1 || linkedNothing.MatchString(errOut) {
				t.Fatalf("%s %q to %q must miss the kept binary: code %d out %q err %q", c.name, c.before, c.after, code, out, errOut)
			}
		})
	}
}

func TestAPassingPackageRerunAfterAGodebugChangeIsARealRun(t *testing.T) {
	env(t)
	marker := filepath.Join(t.TempDir(), "runs")
	dir := coverRepo(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestA(t *testing.T) {\n\tf, err := os.OpenFile(" + strconv.Quote(marker) + ", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tdefer f.Close()\n\tf.WriteString(\"x\\n\")\n}\n",
	})
	args := []string{"-all", "-build", "native", "-cache", t.TempDir(), "./..."}
	runs := func() int {
		raw, _ := os.ReadFile(marker)
		return strings.Count(string(raw), "x")
	}
	t.Setenv("GODEBUG", "")
	for range 2 {
		if code, out, errOut := run(t, dir, args...); code != 0 {
			t.Fatalf("code %d out %q err %q", code, out, errOut)
		}
	}
	if runs() != 1 {
		t.Fatalf("an unchanged rerun must replay: %d real runs", runs())
	}
	t.Setenv("GODEBUG", "panicnil=1")
	code, out, errOut := run(t, dir, args...)
	if code != 0 || strings.Contains(out, "(cached)") || runs() != 2 {
		t.Fatalf("a GODEBUG change must run the test again: code %d runs %d out %q err %q", code, runs(), out, errOut)
	}
}
