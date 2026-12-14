// Package gocheckcompilerdirectives is the gocheckcompilerdirectives analyzer of 4d63.com/gocheckcompilerdirectives v1.4.0,
// owned by vxc: it reports //go: directives that the compiler would silently ignore.
package gocheckcompilerdirectives

import (
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports //go: compiler directives that are padded with spaces or name no known directive.
var Analyzer = &analysis.Analyzer{
	Name: "gocheckcompilerdirectives",
	Doc:  "Checks that go compiler directive comments (//go:) are valid.",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		for _, group := range file.Comments {
			for _, comment := range group.List {
				text := comment.Text
				if !strings.HasPrefix(text, "//") {
					continue
				}
				start := 2
				spaces := 0
				for _, c := range text[start:] {
					if c == ' ' {
						spaces++
						continue
					}
					break
				}
				start += spaces
				if !strings.HasPrefix(text[start:], "go:") {
					continue
				}
				start += 3
				end := strings.Index(text[start:], " ")
				if end == -1 {
					continue
				}
				directive := text[start : start+end]
				if len(directive) == 0 {
					continue
				}
				prefix := text[:start+end]
				if spaces > 0 {
					pass.ReportRangef(comment, "compiler directive contains space: %s", prefix)
				}
				if !isKnown(directive) {
					pass.ReportRangef(comment, "compiler directive unrecognized: %s", prefix)
				}
			}
		}
	}
	return nil, nil
}

func isKnown(directive string) bool {
	for _, k := range known {
		if directive == k {
			return true
		}
	}
	return false
}

var known = []string{
	"build",
	"cgo_dynamic_linker",
	"cgo_export_dynamic",
	"cgo_export_static",
	"cgo_import_dynamic",
	"cgo_import_static",
	"cgo_ldflag",
	"cgo_unsafe_args",
	"debug",
	"embed",
	"fix",
	"generate",
	"linkname",
	"nocheckptr",
	"noescape",
	"noinline",
	"nointerface",
	"norace",
	"nosplit",
	"notinheap",
	"nowritebarrier",
	"nowritebarrierrec",
	"systemstack",
	"uintptrescapes",
	"uintptrkeepalive",
	"wasmimport",
	"wasmexport",
	"yeswritebarrierrec",
}
