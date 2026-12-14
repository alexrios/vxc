// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/fieldalignment/fieldalignment_test.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fieldalignment_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/fieldalignment"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestTest(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.RunWithSuggestedFixes(t, testdata, fieldalignment.Analyzer, "a")
}
