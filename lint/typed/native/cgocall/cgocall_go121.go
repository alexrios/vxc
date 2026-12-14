// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/cgocall/cgocall_go121.go; DO NOT EDIT.

// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build go1.21

package cgocall

import "go/types"

func setGoVersion(tc *types.Config, pkg *types.Package) {
	tc.GoVersion = pkg.GoVersion()
}
