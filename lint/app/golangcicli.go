package app

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const golangciCLIDoc = "https://vxc.versatile.sh/docs/guide/linter/cli#coming-from-golangci-lint"

var golangciOnlyFlags = []string{
	"D", "E", "allow-parallel-runners", "allow-serial-runners", "color", "cpu-profile-path", "default", "disable",
	"disable-all", "enable", "enable-all", "enable-only", "fast", "fast-only", "fix", "issues-exit-code",
	"mem-profile-path", "modules-download-mode", "out-format", "path-mode", "path-prefix", "presets",
	"print-issued-lines", "print-linter-name", "print-resources-usage", "show-stats", "skip-dirs", "skip-files",
	"sort-results", "tests", "trace-path",
}

func golangciAliases(fs *flag.FlagSet) {
	alias := func(name, target string) {
		fs.Func(name, "golangci-lint's name for -"+target, func(v string) error { return fs.Set(target, v) })
	}
	alias("c", "config")
	alias("j", "workers")
	alias("concurrency", "workers")
	fs.BoolFunc("n", "golangci-lint's name for -new", func(v string) error { return fs.Set("new", v) })
	fs.Func("build-tags", "golangci-lint's comma-separated build tags, repeatable; added to -tags", func(v string) error {
		if prev := fs.Lookup("tags").Value.String(); prev != "" {
			v = prev + "," + v
		}
		return fs.Set("tags", v)
	})
	ignored := func(string) error { return nil }
	fs.BoolFunc("v", "accepted for golangci-lint command lines; changes nothing", ignored)
	fs.BoolFunc("verbose", "accepted for golangci-lint command lines; changes nothing", ignored)
}

func golangciOnly(name string) bool {
	return slices.Contains(golangciOnlyFlags, name) || strings.HasPrefix(name, "output.")
}

func parseLint(fs *flag.FlagSet, args []string, errOut io.Writer) ([]string, error) {
	var held bytes.Buffer
	fs.SetOutput(&held)
	defer fs.SetOutput(errOut)
	var paths []string
	for {
		if err := fs.Parse(args); err != nil {
			if name, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -"); ok && golangciOnly(name) {
				return nil, fmt.Errorf("vxlint: flag %s of golangci-lint is not supported; see %s", dashed(name), golangciCLIDoc)
			}
			_, _ = held.WriteTo(errOut)
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return paths, nil
		}
		if used := len(args) - len(rest); used > 0 && args[used-1] == "--" {
			return append(paths, rest...), nil
		}
		paths = append(paths, rest[0])
		args = rest[1:]
	}
}

func dashed(name string) string {
	if len(name) == 1 {
		return "-" + name
	}
	return "--" + name
}

func lintRoot(paths []string) (string, error) {
	root, _, err := lintScope(paths)
	return root, err
}

func lintScope(paths []string) (string, pathScope, error) {
	if len(paths) == 0 {
		return ".", pathScope{}, nil
	}
	dirs := make([]string, len(paths))
	for i, p := range paths {
		dirs[i] = pathDir(p)
	}
	for i, d := range dirs {
		if !slices.ContainsFunc(dirs, func(o string) bool { return !within(d, o) }) {
			return dirs[i], pathScope{}, nil
		}
	}
	abs := make([]string, len(dirs))
	for i, d := range dirs {
		if _, err := os.Stat(d); err != nil {
			return "", pathScope{}, err
		}
		a, err := filepath.Abs(d)
		if err != nil {
			return "", pathScope{}, err
		}
		abs[i] = a
	}
	return relativeTo(commonDir(abs)), pathScope{dirs: abs}, nil
}

func relativeTo(abs string) string {
	wd, err := os.Getwd()
	if err != nil {
		return abs
	}
	if rel, err := filepath.Rel(wd, abs); err == nil {
		return rel
	}
	return abs
}

func pathDir(arg string) string {
	if arg == "..." {
		return "."
	}
	if dir, ok := strings.CutSuffix(arg, "/..."); ok && dir != "" {
		return dir
	}
	return arg
}

func within(dir, other string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(other))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func configuredWorkers(fs *flag.FlagSet, workers int, d *delegation) int {
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "workers" })
	if !given && d != nil && d.concurrency > 0 {
		return d.concurrency
	}
	return workers
}
