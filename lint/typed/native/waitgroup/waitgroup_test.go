// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/waitgroup/waitgroup_test.go; DO NOT EDIT.

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package waitgroup_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/waitgroup"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), waitgroup.Analyzer, "a")
}
