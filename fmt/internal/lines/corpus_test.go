//go:build parity

package lines_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/internal/lines"
)

func TestCorpusAgainstGolines(t *testing.T) {
	bin, root := os.Getenv("VX_GOLINES"), os.Getenv("VX_LINES_CORPUS")
	if bin == "" || root == "" {
		t.Fatal("set VX_GOLINES to a golangci/golines v0.16.0 binary and VX_LINES_CORPUS to a directory of Go files")
	}
	same, total, errs, refErrs, generated := 0, 0, 0, 0, 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() && (d.Name() == "vendor" || d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && path != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		cmd := exec.Command(bin, "--base-formatter=gofmt")
		cmd.Stdin = bytes.NewReader(src)
		if want, werr := cmd.Output(); werr == nil && len(want) == 0 && len(src) > 0 {
			generated++
		} else if werr == nil {
			total++
			compareOne(t, path, src, want, &same, &errs, total)
		} else {
			refErrs++
		}
		return nil
	})
	t.Logf("%s: %d of %d files byte-identical to golines, %d errors; golines failed on %d and skipped %d generated files", filepath.Base(root), same, total, errs, refErrs, generated)
}

func compareOne(t *testing.T, path string, src, want []byte, same, errs *int, total int) {
	t.Helper()
	got, err := lines.Process(src, lines.Default())
	switch {
	case err != nil:
		*errs++
		t.Errorf("error where golines formats: %s: %v", path, err)
	case bytes.Equal(got, want):
		*same++
	default:
		t.Errorf("differs from golines v0.16.0: %s", path)
	}
}
