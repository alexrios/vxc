// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/framepointer/framepointer.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package framepointer

import (
	"go/build"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/analysis/analyzerutil"
	"golang.org/x/tools/go/analysis"
)

const Doc = "report assembly that clobbers the frame pointer before saving it"

var Analyzer = &analysis.Analyzer{
	Name: "framepointer",
	Doc:  Doc,
	URL:  "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/framepointer",
	Run:  run,
}

type arch struct {
	isFPWrite             func(string) bool
	isFPRead              func(string) bool
	isUnconditionalBranch func(string) bool
}

var re = regexp.MustCompile

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

var arches = sync.OnceValue(func() map[string]arch {
	return map[string]arch{
		"amd64": {
			isFPWrite: re(`,\s*BP$`).MatchString,
			isFPRead:  re(`\bBP\b`).MatchString,
			isUnconditionalBranch: func(s string) bool {
				return hasAnyPrefix(s, "JMP", "RET")
			},
		},
		"arm64": {
			isFPWrite: func(s string) bool {
				if i := strings.LastIndex(s, ","); i > 0 && strings.HasSuffix(s[i:], "R29") {
					return true
				}
				if hasAnyPrefix(s, "LDP", "LDAXP", "LDXP", "CASP") {

					lp := strings.LastIndex(s, "(")
					rp := strings.LastIndex(s, ")")
					if lp > -1 && lp < rp {
						return strings.Contains(s[lp:rp], ",") && strings.Contains(s[lp:rp], "R29")
					}
				}
				return false
			},
			isFPRead: re(`\bR29\b`).MatchString,
			isUnconditionalBranch: func(s string) bool {

				if i := strings.IndexFunc(s, unicode.IsSpace); i > 0 {
					s = s[:i]
				}
				return s == "B" || s == "JMP" || s == "RET"
			},
		},
	}
})

func run(pass *analysis.Pass) (any, error) {
	arch, ok := arches()[build.Default.GOARCH]
	if !ok {
		return nil, nil
	}
	if build.Default.GOOS != "linux" && build.Default.GOOS != "darwin" {
		return nil, nil
	}

	var sfiles []string
	for _, fname := range pass.OtherFiles {
		if strings.HasSuffix(fname, ".s") && pass.Pkg.Path() != "runtime" {
			sfiles = append(sfiles, fname)
		}
	}

	for _, fname := range sfiles {
		content, tf, err := analyzerutil.ReadFile(pass, fname)
		if err != nil {
			return nil, err
		}

		lines := strings.SplitAfter(string(content), "\n")
		active := false
		for lineno, line := range lines {
			lineno++

			if i := strings.Index(line, "//"); i >= 0 {
				line = line[:i]
			}
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			if strings.HasPrefix(line, "TEXT") && strings.Contains(line, "(SB)") && strings.Contains(line, "$0") {
				active = true
				continue
			}
			if !active {
				continue
			}

			if arch.isFPWrite(line) {
				pass.Reportf(tf.LineStart(lineno), "frame pointer is clobbered before saving")
				active = false
				continue
			}
			if arch.isFPRead(line) || arch.isUnconditionalBranch(line) {
				active = false
				continue
			}
		}
	}
	return nil, nil
}
