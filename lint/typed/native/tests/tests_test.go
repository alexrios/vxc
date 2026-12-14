// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/tests/tests_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tests_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/tests"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, tests.Analyzer,
		"a",
		"b_x_test",
		"divergent",
		"typeparams",
	)
}
