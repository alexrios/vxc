// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/cgocall/cgocall_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cgocall_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/cgocall"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	t.Setenv("GOCACHE", t.TempDir())
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, cgocall.Analyzer, "a", "b", "c", "typeparams")
}
