package analysisutil

import (
	"go/ast"
	"slices"
	"strconv"
)

// Imports reports whether the file imports any of the supplied package paths.
func Imports(file *ast.File, pkgs ...string) bool {
	for _, i := range file.Imports {
		if i.Path == nil {
			continue
		}

		path, err := strconv.Unquote(i.Path.Value)
		if err != nil {
			continue
		}
		if slices.Contains(pkgs, path) {
			return true
		}
	}
	return false
}
