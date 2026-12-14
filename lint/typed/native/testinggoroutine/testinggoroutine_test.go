// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/testinggoroutine/testinggoroutine_test.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package testinggoroutine_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/testinggoroutine"
	"golang.org/x/tools/go/analysis/analysistest"
)

func init() {
	testinggoroutine.Analyzer.Flags.Set("subtest", "true")
}

func Test(t *testing.T) {
	testdata := analysistest.TestData()
	pkgs := []string{"a", "typeparams"}
	analysistest.Run(t, testdata, testinggoroutine.Analyzer, pkgs...)
}
