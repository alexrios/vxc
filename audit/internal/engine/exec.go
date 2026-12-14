package engine

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
)

// TestBinaryName returns the file name go test -c gives the test binary of importPath.
func TestBinaryName(importPath string) string {
	dir, elem := path.Split(importPath)
	if dir != "" && isVersionElement(elem) {
		_, elem = path.Split(path.Dir(importPath))
	}
	return elem + ".test"
}

func isVersionElement(s string) bool {
	if len(s) < 2 || s[0] != 'v' || s == "v1" || s[1] == '0' {
		return false
	}
	for _, c := range s[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// FirstErrorLine returns the first compiler message line of out, skipping package headers.
func FirstErrorLine(out []byte) string {
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return "build failed"
}

// BuildTests compiles the test binaries of importPaths in one go command, into outDir under their TestBinaryName; names must be unique.
func BuildTests(ctx context.Context, dir, tags, outDir string, importPaths []string) error {
	if len(importPaths) == 0 {
		return nil
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	args := []string{"test", "-c", "-o", outDir + string(os.PathSeparator)}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	cmd := exec.CommandContext(ctx, "go", append(args, importPaths...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go test -c: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// BuildTest compiles the test binary of importPath into out with go test -c, in dir, optionally through a build overlay and tags.
func BuildTest(ctx context.Context, dir, importPath, tags, overlay, out string) error {
	args := []string{"test", "-vet=off", "-c", "-o", out}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	args = append(args, importPath)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go test -c %s: %w: %s", importPath, err, strings.TrimSpace(stderr.String()))
	}
	if _, err := os.Stat(out); err != nil {
		return fmt.Errorf("go test -c %s: no test binary (package has no tests?)", importPath)
	}
	return nil
}
