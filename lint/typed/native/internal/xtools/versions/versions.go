// Code generated from golang.org/x/tools@v0.52.0/internal/versions/versions.go; DO NOT EDIT.

// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package versions

import (
	"strings"
)

func Lang(x string) string {
	v := lang(stripGo(x))
	if v == "" {
		return ""
	}
	return x[:2+len(v)]
}

func Compare(x, y string) int { return compare(stripGo(x), stripGo(y)) }

func IsValid(x string) bool { return isValid(stripGo(x)) }

func stripGo(v string) string {
	v, _, _ = strings.Cut(v, "-")
	if len(v) < 2 || v[:2] != "go" {
		return ""
	}
	return v[2:]
}
