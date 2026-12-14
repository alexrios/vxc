// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/findcall/findcall_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package findcall_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/findcall"
	"golang.org/x/tools/go/analysis/analysistest"
)

func init() {
	findcall.Analyzer.Flags.Set("name", "println")
}

func TestFromStringLiterals(t *testing.T) {

	for _, test := range [...]struct {
		desc    string
		pkgpath string
		files   map[string]string
	}{
		{
			desc:    "SimpleTest",
			pkgpath: "main",
			files: map[string]string{"main/main.go": `package main // want package:"found"

func main() {
	println("hello") // want "call of println"
	print("goodbye") // not a call of println
}

func println(s string) {} // want println:"found"`,
			},
		},
	} {
		t.Run(test.desc, func(t *testing.T) {
			dir, cleanup, err := analysistest.WriteFiles(test.files)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			analysistest.Run(t, dir, findcall.Analyzer, test.pkgpath)
		})
	}
}

func TestFromFileSystem(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.RunWithSuggestedFixes(t, testdata, findcall.Analyzer, "a")
}
