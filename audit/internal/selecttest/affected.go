package selecttest

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

// Affected is the packages whose tests a diff can change; All is set, with its reason, when a change cannot be attributed to a package.
type Affected struct {
	Files    []string `json:"files"`
	Packages []string `json:"packages"`
	All      string   `json:"all,omitempty"`
}

// AffectedPackages returns the packages with tests that depend on a package changed since the git ref, from the reverse import graph and with no coverage map needed.
func AffectedPackages(ctx context.Context, dir, since string, pkgs []golist.Package, reverse Reverse) (Affected, error) {
	git, err := gitChanges(ctx, dir, since)
	if err != nil {
		return Affected{}, err
	}
	dirs := map[string]string{}
	for _, p := range pkgs {
		rel, err := filepath.Rel(dir, p.Dir)
		if err != nil {
			return Affected{}, fmt.Errorf("package %s: %w", p.ImportPath, err)
		}
		dirs[filepath.ToSlash(rel)] = p.ImportPath
	}
	out := Affected{Files: git.names}
	changed := map[string]bool{}
	for _, name := range git.names {
		if isModFile(name) {
			out.All = "go.mod or go.sum changed: " + name
			continue
		}
		importPath, ok := nearestPackage(dirs, path.Dir(name))
		if !ok {
			if out.All == "" {
				out.All = "changed file outside any package: " + name
			}
			continue
		}
		changed[importPath] = true
	}
	if len(changed) > 0 {
		for importPath := range changed {
			for dep := range reachable(reverse, importPath) {
				changed[strings.TrimSuffix(dep, "_test")] = true
			}
		}
	}
	out.Packages = testedAmong(pkgs, changed)
	return out, nil
}

func nearestPackage(dirs map[string]string, dir string) (string, bool) {
	for {
		if p, ok := dirs[dir]; ok {
			return p, true
		}
		if dir == "." || dir == "/" || dir == "" {
			return "", false
		}
		dir = path.Dir(dir)
	}
}

func testedAmong(pkgs []golist.Package, set map[string]bool) []string {
	var out []string
	for _, p := range pkgs {
		if hasTests(p) && set[p.ImportPath] {
			out = append(out, p.ImportPath)
		}
	}
	sort.Strings(out)
	return out
}
