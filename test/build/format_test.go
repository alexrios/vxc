package build_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/build"
)

const formatRecord = "testdata/format"

func buildSources(t *testing.T) string {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") || n == "format.go" {
			continue
		}
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s\x00%s\x00", n, strings.ReplaceAll(string(b), "\r\n", "\n"))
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
