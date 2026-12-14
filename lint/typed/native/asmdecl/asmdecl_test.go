// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/asmdecl/asmdecl_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package asmdecl_test

import (
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/asmdecl"
	"golang.org/x/tools/go/analysis/analysistest"
)

var goosarches = []string{
	"linux/amd64",
	"linux/386",
	"linux/arm",

	"linux/mips64",
	"linux/s390x",
	"linux/ppc64",
	"linux/mips",
	"js/wasm",
	"linux/riscv64",
}

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	for _, goosarch := range goosarches {
		t.Run(goosarch, func(t *testing.T) {
			i := strings.Index(goosarch, "/")
			os.Setenv("GOOS", goosarch[:i])
			os.Setenv("GOARCH", goosarch[i+1:])
			analysistest.Run(t, testdata, asmdecl.Analyzer, "a")
		})
	}
}
