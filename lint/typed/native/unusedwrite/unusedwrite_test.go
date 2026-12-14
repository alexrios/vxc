// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/unusedwrite/unusedwrite_test.go; DO NOT EDIT.

// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package unusedwrite_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
	"github.com/versatile-sh/vxc/lint/typed/native/unusedwrite"
)

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, unusedwrite.Analyzer, "a", "importsunsafe")
}
