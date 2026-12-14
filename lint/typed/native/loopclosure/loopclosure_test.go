// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/loopclosure/loopclosure_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package loopclosure_test

import (
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/testfiles"
	"github.com/versatile-sh/vxc/lint/typed/native/loopclosure"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestVersions(t *testing.T) {
	dir := testfiles.ExtractTxtarFileToTmp(t, filepath.Join(analysistest.TestData(), "src", "versions", "go22.txtar"))
	analysistest.Run(t, dir, loopclosure.Analyzer, "golang.org/fake/versions")
}
