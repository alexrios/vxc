// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/stringintconv/preserve_test.go; DO NOT EDIT.

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stringintconv_test

import (
	"fmt"
	"math"
	"testing"
	"unicode/utf8"
)

func TestFixPreservesBehavior(t *testing.T) {
	oracle := func(x int64, inRange bool) string {
		if !inRange || x < 0 || x > utf8.MaxRune {
			return "\uFFFD"
		}
		return string(rune(x))
	}

	signed := []int64{
		math.MinInt64, math.MinInt32 - 1, math.MinInt32, -1, 0, 'x',
		0xD800, utf8.MaxRune, utf8.MaxRune + 1, math.MaxInt32, math.MaxInt32 + 1,
		1<<32 + 'x',
		math.MaxInt64,
	}
	for _, x := range signed {
		if got, want := fmt.Sprintf("%c", x), oracle(x, true); got != want {
			t.Errorf("int64 %#x: got %q, want %q", x, got, want)
		}
	}

	unsigned := []uint64{
		0, 'x', 0xD800, utf8.MaxRune, utf8.MaxRune + 1,
		math.MaxInt32, math.MaxInt32 + 1, math.MaxUint32,
		1<<32 + 'x',
		math.MaxUint64,
	}
	for _, x := range unsigned {
		if got, want := fmt.Sprintf("%c", x), oracle(int64(x), x <= math.MaxInt64); got != want {
			t.Errorf("uint64 %#x: got %q, want %q", x, got, want)
		}
	}

	for _, x := range []uint32{0, 'x', utf8.MaxRune + 1, math.MaxInt32 + 1, 1<<31 + 'x', math.MaxUint32} {
		if got, want := string(rune(x)), oracle(int64(x), true); got != want {
			t.Errorf("uint32 %#x: got %q, want %q", x, got, want)
		}
	}
}
