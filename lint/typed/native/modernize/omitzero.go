// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/omitzero.go

// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"go/ast"
	"go/types"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
)

// OmitZeroAnalyzer is the omitzero sub-analyzer of the modernize suite.
var OmitZeroAnalyzer = &analysis.Analyzer{
	Name:     "omitzero",
	Doc:      docOf("omitzero"),
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      omitzero,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_omitzero",
}

func omitzero(pass *analysis.Pass) (any, error) {

	usesKubebuilder := sync.OnceValue(func() bool {
		for _, file := range pass.Files {
			for _, comment := range file.Comments {
				if strings.Contains(comment.Text(), "+kubebuilder:") {
					return true
				}
			}
		}
		return false
	})

	checkField := func(field *ast.Field) {
		typ := pass.TypesInfo.TypeOf(field.Type)
		_, ok := typ.Underlying().(*types.Struct)
		if !ok {

			return
		}
		tag := field.Tag
		if tag == nil {

			return
		}

		tagconv, _ := strconv.Unquote(tag.Value)
		match := omitemptyRegex.FindStringSubmatchIndex(tagconv)
		if match == nil {

			return
		}
		omitEmpty, err := astutil.RangeInStringLiteral(field.Tag, match[2], match[3])
		if err != nil {
			return
		}
		var remove analysis.Range = omitEmpty

		jsonTag := reflect.StructTag(tagconv).Get("json")
		if jsonTag == ",omitempty" {

			if match[1]-match[0] == len(tagconv) {
				remove = field.Tag
			} else {

				remove, err = astutil.RangeInStringLiteral(field.Tag, match[0], match[1])
				if err != nil {
					return
				}
			}
		}

		if usesKubebuilder() {
			return
		}

		pass.Report(analysis.Diagnostic{
			Pos:     field.Tag.Pos(),
			End:     field.Tag.End(),
			Message: "Omitempty has no effect on nested struct fields",
			SuggestedFixes: []analysis.SuggestedFix{
				{
					Message: "Remove redundant omitempty tag",
					TextEdits: []analysis.TextEdit{
						{
							Pos: remove.Pos(),
							End: remove.End(),
						},
					},
				},
				{
					Message: "Replace omitempty with omitzero (behavior change)",
					TextEdits: []analysis.TextEdit{
						{
							Pos:     omitEmpty.Pos(),
							End:     omitEmpty.End(),
							NewText: []byte(",omitzero"),
						},
					},
				},
			}})
	}

	for curFile := range filesUsingGoVersion(pass, versions.Go1_24) {
		for curStruct := range curFile.Preorder((*ast.StructType)(nil)) {
			for _, curField := range curStruct.Node().(*ast.StructType).Fields.List {
				checkField(curField)
			}
		}
	}

	return nil, nil
}
