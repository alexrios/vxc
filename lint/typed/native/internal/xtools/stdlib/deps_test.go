// Code generated from golang.org/x/tools@v0.52.0/internal/stdlib/deps_test.go; DO NOT EDIT.

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stdlib_test

import (
	"iter"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/stdlib"
)

func TestImports(t *testing.T) { testDepsFunc(t, "testdata/nethttp.imports", stdlib.Imports) }
func TestDeps(t *testing.T)    { testDepsFunc(t, "testdata/nethttp.deps", stdlib.Dependencies) }

func testDepsFunc(t *testing.T, filename string, depsFunc func(pkgs ...string) iter.Seq[string]) {
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(data)), "\n")
	got := slices.Collect(depsFunc("net/http"))
	sort.Strings(want)
	sort.Strings(got)
	if diff := cmp.Diff(got, want); diff != "" {
		t.Fatalf("Deps mismatch (-want +got):\n%s", diff)
	}
}

func TestIsBootstrapPackage(t *testing.T) {
	for pkg, want := range map[string]bool{
		"cmd/internal/obj/arm64":             true,
		"sort":                               true,
		"encoding/json":                      false,
		"golang.org/x/tools/internal/stdlib": false,
		"":                                   false,
	} {
		got := stdlib.IsBootstrapPackage(pkg)
		if got != want {
			t.Errorf("IsBootstrapPackage(%q) = %t", pkg, got)
		}
	}

	if stdlib.BootstrapVersion < 24 {
		t.Errorf("BootstrapVersion = %v, want at least go1.24", stdlib.BootstrapVersion)
	}
}
