package app_test

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/app"
)

const updateSnapshots = "VXTEST_UPDATE_SNAPSHOTS"

var flagLine = regexp.MustCompile(`^  -([A-Za-z][\w-]*)`)

func helpText(t *testing.T) string {
	t.Helper()
	env(t)
	t.Setenv("VXTEST_CACHE", "/cache")
	t.Setenv("VXTEST_BUILD", "")
	var out, errOut bytes.Buffer
	if code := app.Test(t.Context(), t.TempDir(), []string{"-h"}, &out, &errOut); code != 0 {
		t.Fatalf("-h exited %d: %s", code, errOut.String())
	}
	return out.String() + errOut.String()
}

func flagNames(text string) []string {
	var names []string
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		if m := flagLine.FindStringSubmatch(sc.Text()); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

func deprecatedFlags(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "flags.deprecated"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for l := range strings.Lines(string(raw)) {
		if name, _, _ := strings.Cut(strings.TrimSpace(l), " "); name != "" && !strings.HasPrefix(name, "#") {
			names = append(names, name)
		}
	}
	return names
}

func TestFlagSetMatchesItsSnapshotAndNoFlagIsRemovedWithoutDeprecation(t *testing.T) {
	got := helpText(t)
	path := filepath.Join("testdata", "flags.golden")
	if os.Getenv(updateSnapshots) != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	have := flagNames(got)
	deprecated := deprecatedFlags(t)
	for _, name := range flagNames(string(raw)) {
		if !slices.Contains(have, name) && !slices.Contains(deprecated, name) {
			t.Errorf("-%s was removed or renamed: a flag stays working for one minor with a stderr warning and an entry in testdata/flags.deprecated, and goes only in a major (docs: CLI compatibility)", name)
		}
	}
	for _, name := range deprecated {
		if !slices.Contains(have, name) {
			t.Errorf("-%s is listed in testdata/flags.deprecated and the flag is gone: a deprecated flag keeps working until the next major", name)
		}
	}
	if t.Failed() {
		return
	}
	if string(raw) != got {
		t.Fatalf("the flag set, a type, a default or a description changed: review it against the compatibility promise, then update the snapshot with %s=1 go test ./test/app -run TestFlagSet and add a changelog fragment\n--- snapshot\n%s\n--- now\n%s", updateSnapshots, raw, got)
	}
}
