// Code generated from golang.org/x/tools@v0.52.0/internal/packagepath/packagepath.go; DO NOT EDIT.

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package packagepath

import (
	pathpkg "path"
	"strings"
)

func CanImport(from, to string) bool {

	if to == "internal" || strings.HasPrefix(to, "internal/") {

		first, _, _ := strings.Cut(from, "/")
		if strings.Contains(first, ".") {
			return false
		}
		if first == "testdata" {
			return false
		}
	}
	if strings.HasSuffix(to, "/internal") {
		return strings.HasPrefix(from, to[:len(to)-len("/internal")])
	}
	if i := strings.LastIndex(to, "/internal/"); i >= 0 {
		return strings.HasPrefix(from, to[:i])
	}
	return true
}

func MaybeStdPackage(path string) bool {

	slash := strings.IndexByte(path, '/')
	if slash < 0 {
		slash = len(path)
	}
	return !strings.Contains(path[:slash], ".") && path != "testdata"
}

func TrimVersionSuffix(path string) string {
	dir, base := pathpkg.Split(path)
	if dir == "" {
		return path
	}

	if len(base) > 1 && base[0] == 'v' && strings.Trim(base[1:], "0123456789") == "" {
		return strings.TrimSuffix(dir, "/")
	}
	return path
}
