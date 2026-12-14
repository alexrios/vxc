package main

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
	"github.com/versatile-sh/vxc/audit/report"
)

func excluded(globs []string, rel string) bool {
	return slices.ContainsFunc(globs, func(g string) bool { return policy.Match(g, rel) })
}

func excludeSources(root string, pkgs []golist.Package, globs []string) []golist.Package {
	if len(globs) == 0 {
		return pkgs
	}
	out := make([]golist.Package, len(pkgs))
	for i, p := range pkgs {
		kept := make([]string, 0, len(p.GoFiles))
		for _, name := range p.GoFiles {
			rel, err := filepath.Rel(root, filepath.Join(p.Dir, name))
			if err != nil || !excluded(globs, filepath.ToSlash(rel)) {
				kept = append(kept, name)
			}
		}
		p.GoFiles = kept
		out[i] = p
	}
	return out
}

func excludeFindings(findings []report.Finding, globs []string) []report.Finding {
	if len(globs) == 0 {
		return findings
	}
	return slices.DeleteFunc(findings, func(f report.Finding) bool { return excluded(globs, f.File) })
}

var vendoredGlobs = []string{"vendor/**", "**/vendor/**", "**/internal/upstream/**", "**/third_party/**"}

func effectiveExclude(root string, opts options) []string {
	out := append([]string(nil), opts.exclude...)
	if opts.includeVendored {
		return out
	}
	out = append(out, vendoredGlobs...)
	return append(out, repoExcludes(root)...)
}

func repoExcludes(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "vxc.yml"))
	if err != nil {
		return nil
	}
	doc, err := yamlmini.Parse(data)
	if err != nil || doc == nil || !doc.IsMap {
		return nil
	}
	lint := doc.M["lint"]
	if lint == nil || !lint.IsMap || lint.M["exclude"] == nil || !lint.M["exclude"].IsList {
		return nil
	}
	var out []string
	for _, n := range lint.M["exclude"].List {
		if !n.IsMap && !n.IsList && !n.Null {
			out = append(out, n.Scalar)
		}
	}
	return out
}
