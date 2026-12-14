// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/reflectvaluecompare/reflectvaluecompare_test.go; DO NOT EDIT.

// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package reflectvaluecompare_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/reflectvaluecompare"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestReflectValueCompare(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, reflectvaluecompare.Analyzer, "a")
}
