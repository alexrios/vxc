package prof

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

var goRootBin = sync.OnceValue(func() string {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return ""
	}
	return filepath.Join(root, "bin")
})

// goTestEnv applies what go test adds to a test process: GOROOT/bin first on PATH and PWD set to the package directory.
func goTestEnv(env []string, dir string) []string {
	if bin := goRootBin(); bin != "" {
		path := envValue(env, "PATH")
		if path == "" {
			env = append(env, "PATH="+bin)
		} else {
			env = append(env, "PATH="+bin+string(os.PathListSeparator)+path)
		}
	}
	if filepath.IsAbs(dir) {
		env = append(env, "PWD="+dir)
	}
	return env
}

// goTestBinary places a copy of bin where go test would run it and returns the path and a cleanup.
// With profile flags go test runs <cwd>/<pkg>.test, so a profiled run gets a path with the same directory depths and lengths under the temp dir; other runs get <tmp>/go-build<digits>/b001/.
func goTestBinary(bin, outputDir string) (string, func(), error) {
	root, err := os.MkdirTemp("", "go-build")
	if err != nil {
		return "", nil, err
	}
	dir := filepath.Join(root, "b001")
	if tmp, parent := os.TempDir(), filepath.Dir(outputDir); outputDir != "" && len(parent) > len(tmp)+1 && len(filepath.Base(outputDir)) > 0 {
		_ = os.Remove(root)
		root = uniqueDir(tmp, len(parent)-len(tmp)-1)
		dir = uniqueDir(root, len(filepath.Base(outputDir)))
	}
	cleanup := func() { _ = os.RemoveAll(root) }
	if err := os.MkdirAll(dir, 0o700); err != nil {
		cleanup()
		return "", nil, err
	}
	target := filepath.Join(dir, filepath.Base(bin))
	if err := os.Link(bin, target); err != nil {
		if err := copyExecutable(bin, target); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	return target, cleanup, nil
}

func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
