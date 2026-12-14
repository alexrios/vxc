// Package version is the minimal clean-room replacement for the go-version module that revive links.
// It parses and compares dotted version numbers with optional pre-release and metadata parts.
package version

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a parsed dotted version number.
type Version struct {
	segments []int64
	pre      string
	meta     string
}

// NewVersion parses s, which may start with a v and end with a pre-release and a metadata part.
func NewVersion(s string) (*Version, error) {
	rest := strings.TrimPrefix(s, "v")
	end := 0
	for end < len(rest) && (rest[end] == '.' || rest[end] >= '0' && rest[end] <= '9') {
		end++
	}
	var segs []int64
	for _, p := range strings.Split(rest[:end], ".") {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("malformed version: %s", s)
		}
		segs = append(segs, n)
	}
	for len(segs) < 3 {
		segs = append(segs, 0)
	}
	rest = rest[end:]
	core, meta, hasMeta := strings.Cut(rest, "+")
	pre := core
	if strings.HasPrefix(pre, "-") && identifiers(pre[1:]) {
		pre = pre[1:]
	}
	if hasMeta && !identifiers(meta) || pre != "" && !identifiers(pre) {
		return nil, fmt.Errorf("malformed version: %s", s)
	}
	return &Version{segments: segs, pre: pre, meta: meta}, nil
}

// Must returns v, or panics when err is not nil.
func Must(v *Version, err error) *Version {
	if err != nil {
		panic(err)
	}
	return v
}

func identifiers(s string) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" {
			return false
		}
		for _, c := range part {
			if c != '-' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
				return false
			}
		}
	}
	return true
}

// String renders the version with at least three segments.
func (v *Version) String() string {
	parts := make([]string, len(v.segments))
	for i, n := range v.segments {
		parts[i] = strconv.FormatInt(n, 10)
	}
	s := strings.Join(parts, ".")
	if v.pre != "" {
		s += "-" + v.pre
	}
	if v.meta != "" {
		s += "+" + v.meta
	}
	return s
}

// GreaterThanOrEqual reports whether v sorts at or after o.
func (v *Version) GreaterThanOrEqual(o *Version) bool { return v.Compare(o) >= 0 }

// Compare returns -1, 0 or 1; metadata is ignored, and pre-releases count only for equal segment counts.
func (v *Version) Compare(o *Version) int {
	for i := 0; i < max(len(v.segments), len(o.segments)); i++ {
		if c := cmpInt(segment(v, i), segment(o, i)); c != 0 {
			return c
		}
	}
	switch {
	case v.pre == o.pre || len(v.segments) != len(o.segments):
		return 0
	case v.pre == "":
		return 1
	case o.pre == "":
		return -1
	}
	return comparePre(v.pre, o.pre)
}

func segment(v *Version, i int) int64 {
	if i < len(v.segments) {
		return v.segments[i]
	}
	return 0
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func comparePre(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(as), len(bs)); i++ {
		var x, y string
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if c := comparePart(x, y); c != 0 {
			return c
		}
	}
	return 0
}

func comparePart(a, b string) int {
	if a == b {
		return 0
	}
	an, aerr := strconv.ParseInt(a, 10, 64)
	bn, berr := strconv.ParseInt(b, 10, 64)
	switch {
	case a == "":
		if berr == nil {
			return -1
		}
		return 1
	case b == "":
		if aerr == nil {
			return 1
		}
		return -1
	case aerr == nil && berr != nil:
		return -1
	case aerr != nil && berr == nil:
		return 1
	case aerr != nil && a > b:
		return 1
	case an > bn:
		return 1
	}
	return -1
}
