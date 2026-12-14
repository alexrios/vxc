// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/httpresponse/httpresponse_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httpresponse_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/httpresponse"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, httpresponse.Analyzer, "a", "typeparams")
}
