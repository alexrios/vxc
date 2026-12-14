// Code generated from golang.org/x/tools@v0.52.0/internal/versions/types.go; DO NOT EDIT.

// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package versions

import (
	"go/ast"
	"go/types"
)

func FileVersion(info *types.Info, file *ast.File) string {

	if v := info.FileVersions[file]; IsValid(v) {
		return v
	}

	return Future
}
