package apply

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Compile builds the test binaries of the directories under root with go test -run ^$, dropping imports the compiler reports unused.
func Compile(root string, dirs []string) error {
	if len(dirs) == 0 {
		return nil
	}
	var err error
	for range 5 {
		var out []byte
		if out, err = compileOnce(root, dirs); err == nil {
			return nil
		}
		if !dropUnused(root, out) {
			return err
		}
	}
	return err
}

var unusedImportRE = regexp.MustCompile(`(?m)^(\S+\.go):(\d+):\d+: "[^"]+" imported (?:as \S+ )?and not used`)

func dropUnused(root string, out []byte) bool {
	changed := false
	for _, m := range unusedImportRE.FindAllSubmatch(out, -1) {
		path := string(m[1])
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		line, _ := strconv.Atoi(string(m[2]))
		src, err := os.ReadFile(path)
		if err != nil || line < 1 {
			continue
		}
		lines := bytes.Split(src, []byte("\n"))
		if line > len(lines) {
			continue
		}
		l := bytes.TrimSpace(lines[line-1])
		switch {
		case bytes.HasPrefix(l, []byte("import ")) && !bytes.HasSuffix(l, []byte("(")):
			lines[line-1] = nil
		case bytes.HasPrefix(l, []byte(`"`)) || bytes.Contains(l, []byte(` "`)):
			lines[line-1] = nil
		default:
			continue
		}
		if os.WriteFile(path, bytes.Join(lines, []byte("\n")), 0o644) == nil {
			changed = true
		}
	}
	return changed
}

func compileOnce(root string, dirs []string) ([]byte, error) {
	args := []string{"test", "-count=1", "-run", "^$"}
	for _, d := range dirs {
		args = append(args, pkgArg(d))
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return out, nil
}

func pkgArg(dir string) string {
	clean := filepath.ToSlash(filepath.Clean(dir))
	if clean == "." {
		return "."
	}
	return "./" + clean
}
