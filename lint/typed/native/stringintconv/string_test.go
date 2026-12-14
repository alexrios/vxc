// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/stringintconv/string_test.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stringintconv_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/stringintconv"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, stringintconv.Analyzer, "a", "typeparams")
	analysistest.RunWithSuggestedFixes(t, testdata, stringintconv.Analyzer, "fix")
}
