// Code generated from golang.org/x/tools@v0.52.0/internal/versions/features.go; DO NOT EDIT.

// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package versions

const (
	Go1_17 = "go1.17"
	Go1_18 = "go1.18"
	Go1_19 = "go1.19"
	Go1_20 = "go1.20"
	Go1_21 = "go1.21"
	Go1_22 = "go1.22"
	Go1_23 = "go1.23"
	Go1_24 = "go1.24"
	Go1_25 = "go1.25"
	Go1_26 = "go1.26"
	Go1_27 = "go1.27"
)

const Future = ""

func AtLeast(v, release string) bool {
	if v == Future {
		return true
	}
	return Compare(Lang(v), Lang(release)) >= 0
}

func Before(v, release string) bool {
	if v == Future {
		return false
	}
	return Compare(Lang(v), Lang(release)) < 0
}
