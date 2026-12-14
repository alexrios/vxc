// Package testify holds the testify import paths the checkers match.
package testify

const (
	// ModulePath is the root import path of the Testify module.
	ModulePath = "github.com/stretchr/testify"

	// AssertPkgName is the declared name of the Testify assert package.
	AssertPkgName = "assert"
	// HTTPPkgName is the declared name of the Testify http package.
	HTTPPkgName = "http"
	// MockPkgName is the declared name of the Testify mock package.
	MockPkgName = "mock"
	// RequirePkgName is the declared name of the Testify require package.
	RequirePkgName = "require"
	// SuitePkgName is the declared name of the Testify suite package.
	SuitePkgName = "suite"

	// AssertPkgPath is the import path of the Testify assert package.
	AssertPkgPath = ModulePath + "/" + AssertPkgName
	// HTTPPkgPath is the import path of the Testify http package.
	HTTPPkgPath = ModulePath + "/" + HTTPPkgName
	// MockPkgPath is the import path of the Testify mock package.
	MockPkgPath = ModulePath + "/" + MockPkgName
	// RequirePkgPath is the import path of the Testify require package.
	RequirePkgPath = ModulePath + "/" + RequirePkgName
	// SuitePkgPath is the import path of the Testify suite package.
	SuitePkgPath = ModulePath + "/" + SuitePkgName
)
