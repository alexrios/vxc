// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/framepointer/framepointer_test.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package framepointer_test

import (
	"runtime"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/framepointer"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skipf("test for GOOS=%s is not implemented", runtime.GOOS)
	}
	analysistest.Run(t, analysistest.TestData(), framepointer.Analyzer, "a")
}
