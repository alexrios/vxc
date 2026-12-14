package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestVendoredAndUpstreamTreesAreExcludedUnlessIncluded(t *testing.T) {
	root := t.TempDir()
	yml := "lint:\n  rules: {}\n  exclude:\n    - kit/golangcisettings/internal/upstream/**\n    - fmt/internal/gofmt/rewrite.go\n"
	if err := os.WriteFile(filepath.Join(root, "vxc.yml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	globs := effectiveExclude(root, options{exclude: stringList{"gen/**"}})
	for _, rel := range []string{
		"vendor/x/y.go",
		"a/vendor/x/y.go",
		"kit/golangcisettings/internal/upstream/p/q.go",
		"lint/host/internal/upstream/p/q.go",
		"fmt/internal/gofmt/rewrite.go",
		"third_party/z/z.go",
		"gen/a.go",
	} {
		if !excluded(globs, rel) {
			t.Errorf("%s is not excluded by default", rel)
		}
	}
	for _, rel := range []string{"app/ci.go", "internal/gitrepo/objects.go", "fmt/internal/gofmt/other.go", "upstreamish/a.go"} {
		if excluded(globs, rel) {
			t.Errorf("%s is wrongly excluded", rel)
		}
	}
	kept := effectiveExclude(root, options{exclude: stringList{"gen/**"}, includeVendored: true})
	if !slices.Equal(kept, []string{"gen/**"}) {
		t.Errorf("-include-vendored exclusions = %v, want only the explicit ones", kept)
	}
	if excluded(kept, "vendor/x/y.go") {
		t.Error("-include-vendored still excludes vendor/")
	}
}
