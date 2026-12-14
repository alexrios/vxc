// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/timeformat/timeformat_test.go; DO NOT EDIT.

// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package timeformat_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/timeformat"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.RunWithSuggestedFixes(t, testdata, timeformat.Analyzer, "a")
}
