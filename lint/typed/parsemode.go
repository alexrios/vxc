package typed

import (
	"go/parser"
	"slices"

	"golang.org/x/tools/go/analysis"
)

var objectReaders = map[string]bool{
	"canonicalheader":  true,
	"clickhouselint":   true,
	"copyloopvar":      true,
	"cyclop":           true,
	"decorder":         true,
	"dupl":             true,
	"enumerated":       true,
	"errcheck":         true,
	"errorlint":        true,
	"exhaustive":       true,
	"fatcontext":       true,
	"forbidigo":        true,
	"ginkgolinter":     true,
	"gochecksumtype":   true,
	"gocognit":         true,
	"goconst":          true,
	"gocritic":         true,
	"gocyclo":          true,
	"gochecknoglobals": true,
	"godot":            true,
	"godox":            true,
	"gomoddirectives":  true,
	"gomodguard":       true,
	"gomodguard_v2":    true,
	"gosec":            true,
	"httpresponse":     true,
	"iface":            true,
	"intrange":         true,
	"importas":         true,
	"ineffassign":      true,
	"iotamixing":       true,
	"loggercheck":      true,
	"maintidx":         true,
	"makezero":         true,
	"misspell":         true,
	"modernize":        true,
	"nestif":           true,
	"paralleltest":     true,
	"prealloc":         true,
	"predeclared":      true,
	"promlinter":       true,
	"protogetter":      true,
	"revive":           true,
	"sigchanyzer":      true,
	"spancheck":        true,
	"testinggoroutine": true,
	"thelper":          true,
	"unconvert":        true,
	"unparam":          true,
	"unqueryvet":       true,
	"unreachable":      true,
	"unused":           true,
	"varnamelen":       true,
	"wrapcheck":        true,
}

func readsObjects(a *analysis.Analyzer) bool { return objectReaders[a.Name] }

func parseMode(m mode, run []*analysis.Analyzer) parser.Mode {
	if m == modeSig {
		return parser.SkipObjectResolution
	}
	pmode := parser.AllErrors | parser.ParseComments
	if !slices.ContainsFunc(run, readsObjects) {
		pmode |= parser.SkipObjectResolution
	}
	return pmode
}
