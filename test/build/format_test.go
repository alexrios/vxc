package build_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/build"
)

const formatRecord = "testdata/format"

const filesOfTheClosure = `{{if .Module}}{{if .Module.Main}}{{range .GoFiles}}{{$.ImportPath}}/{{.}}{{"\t"}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$.ImportPath}}/{{.}}{{"\t"}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}{{$.ImportPath}}/{{.}}{{"\t"}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{end}}{{end}}`

var linkArgCode = []string{"../app/native.go", "../app/nativeflags.go"}

func goOutput(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", args...).Output()
	if err != nil {
		t.Fatalf("go %s: %v", strings.Join(args, " "), err)
	}
	return string(out)
}

func buildSources(t *testing.T) string {
	t.Helper()
	files := map[string]string{}
	for line := range strings.SplitSeq(goOutput(t, "list", "-deps", "-f", filesOfTheClosure, "."), "\n") {
		if name, path, ok := strings.Cut(line, "\t"); ok && filepath.Base(name) != "format.go" {
			files[name] = path
		}
	}
	for _, f := range linkArgCode {
		files["link-args/"+filepath.Base(f)] = f
	}
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		b, err := os.ReadFile(files[name])
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s\x00%s\x00", name, strings.ReplaceAll(string(b), "\r\n", "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestChangingTheBuildOutputBumpsTheBuildFormat(t *testing.T) {
	now := build.Format + " " + buildSources(t) + "\n"
	raw, err := os.ReadFile(formatRecord)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if string(raw) == now {
		return
	}
	recordedFormat, _, _ := strings.Cut(string(raw), " ")
	if os.Getenv("VXTEST_FORMAT_RECORD") != "" {
		if recordedFormat == build.Format && os.Getenv("VXTEST_FORMAT_RECORD") != "unchanged" {
			t.Fatalf("test/build changed and Format is still %q: bump build.Format when the bytes of an archive or a test binary change, or set VXTEST_FORMAT_RECORD=unchanged when they cannot", build.Format)
		}
		if err := os.MkdirAll(filepath.Dir(formatRecord), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(formatRecord, []byte(now), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("test/build changed since the recorded build format %q: bump build.Format in format.go if the output of a build changes, then record it with VXTEST_FORMAT_RECORD=1 go test -run TestChangingTheBuildOutputBumpsTheBuildFormat (VXTEST_FORMAT_RECORD=unchanged when the output cannot change)", recordedFormat)
}
