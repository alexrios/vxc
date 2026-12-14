package analysisutil

import (
	"go/types"
	"strings"
)

// IsPkg matches the package name and import path after stripping a leading vendor/ from the path.
func IsPkg(pkg *types.Package, name, path string) bool {
	return pkg.Name() == name && trimVendor(pkg.Path()) == path
}

func trimVendor(path string) string {
	if strings.HasPrefix(path, "vendor/") {
		return path[len("vendor/"):]
	}
	return path
}
