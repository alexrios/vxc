package typed

import "strings"

// ContextcheckScope returns what golangci-lint's contextcheck wrapper applies: the analyzer skips every package whose repository root differs from the root of a linted package.
func ContextcheckScope(linted []string) func(pkgPath string) bool {
	roots := make(map[string]bool, len(linted))
	for _, p := range linted {
		roots[repositoryRoot(p)] = true
	}
	return func(pkgPath string) bool { return len(roots) == 0 || roots[repositoryRoot(pkgPath)] }
}

func repositoryRoot(pkg string) string {
	parts := strings.Split(pkg, "/")
	if len(parts) < 3 || !strings.Contains(parts[0], ".") {
		return parts[0]
	}
	return strings.Join(parts[:3], "/")
}
