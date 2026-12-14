// Code generated from golang.org/x/tools@v0.52.0/internal/refactor/refactor.go; DO NOT EDIT.

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package refactor

import (
	"fmt"
	"go/token"
	"go/types"
)

func FreshName(scope *types.Scope, pos token.Pos, preferred string) string {
	newName := preferred
	for i := 0; ; i++ {
		if _, obj := scope.LookupParent(newName, pos); obj == nil {
			break
		}
		newName = fmt.Sprintf("%s%d", preferred, i)
	}
	return newName
}
