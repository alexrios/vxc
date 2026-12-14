// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/directive/directive_test.go; DO NOT EDIT.

// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package directive_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/directive"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {

	analysistest.Run(t, analysistest.TestData(), directive.Analyzer, "a")
}
