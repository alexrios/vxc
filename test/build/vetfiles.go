package build

import (
	"go/build/constraint"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var nonGoSources = []string{".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F", ".for", ".f90", ".s", ".S", ".sx", ".swig", ".swigcxx"}

// VxlintVets reports whether vxlint can give the verdict of go vet on p: it does not report what the buildtag and directive
// analyzers find in a source file of another language, so a package with a file they could object to is left to go vet.
func VxlintVets(p Package) bool {
	if len(p.CgoFiles) > 0 {
		return false
	}
	for _, name := range sourcesIn(p.Dir) {
		if !slices.Contains(nonGoSources, filepath.Ext(name)) {
			continue
		}
		b, err := fs.ReadFile(os.DirFS(p.Dir), name)
		if err != nil || !plainTags(string(b)) {
			return false
		}
	}
	return true
}

func ignoredGo(p Package) []string {
	var out []string
	for _, name := range sourcesIn(p.Dir) {
		known := slices.ContainsFunc([][]string{p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles}, func(l []string) bool { return slices.Contains(l, name) })
		if filepath.Ext(name) == ".go" && !known {
			out = append(out, name)
		}
	}
	return out
}

func sourcesIn(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if name := e.Name(); !e.IsDir() && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".") {
			out = append(out, name)
		}
	}
	return out
}

func plainTags(text string) bool {
	if strings.Contains(text, "+build") || strings.Contains(text, "go:debug") {
		return false
	}
	header, seen := true, false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "go:build") {
			header = header && (line == "" || strings.HasPrefix(line, "//"))
			continue
		}
		if _, err := constraint.Parse(line); err != nil || !header || seen {
			return false
		}
		seen = true
	}
	return true
}
