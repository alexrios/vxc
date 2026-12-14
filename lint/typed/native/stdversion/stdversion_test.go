// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/stdversion/stdversion_test.go; DO NOT EDIT.

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stdversion_test

import (
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/testfiles"
	"github.com/versatile-sh/vxc/lint/typed/native/stdversion"
	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	dir := testfiles.ExtractTxtarFileToTmp(t, filepath.Join(analysistest.TestData(), "test.txtar"))
	analysistest.Run(t, dir, stdversion.Analyzer,
		"example.com/basic",
		"example.com/despite",
		"example.com/mod20",
		"example.com/mod21",
		"example.com/mod22",
		"example.com/old",
	)
}
