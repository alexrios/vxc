package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// PackageDirectoryMismatchRule checks package names against their containing directories.
type PackageDirectoryMismatchRule struct {
	ignoredDirs *regexp.Regexp
}

const defaultIgnoredDirs = "testdata"

var _ lint.ConfigurableRule = (*PackageDirectoryMismatchRule)(nil)

// Configure selects directories to exclude from the name check.
func (r *PackageDirectoryMismatchRule) Configure(arguments lint.Arguments) error {
	r.ignoredDirs = nil

	if len(arguments) < 1 {
		return r.setIgnoredDirs([]string{defaultIgnoredDirs})
	}

	args, ok := arguments[0].(map[string]any)
	if !ok {
		return fmt.Errorf("invalid argument type: expected map[string]any, got %T", arguments[0])
	}

	for k, v := range args {
		if !isRuleOption(k, "ignoreDirectories") {
			return fmt.Errorf("unknown argument %s for %s rule", k, r.Name())
		}

		ignoredAny, ok := v.([]any)
		if !ok {
			return fmt.Errorf("invalid value %v for argument %s of rule %s, expected []string got %T", v, k, r.Name(), v)
		}

		ignoredDirs := make([]string, len(ignoredAny))
		for i, item := range ignoredAny {
			str, ok := item.(string)
			if !ok {
				return fmt.Errorf("invalid value in %s argument of rule %s: expected string, got %T", k, r.Name(), item)
			}
			ignoredDirs[i] = str
		}

		return r.setIgnoredDirs(ignoredDirs)
	}

	return nil
}

func (r *PackageDirectoryMismatchRule) setIgnoredDirs(ignoredDirs []string) error {
	if len(ignoredDirs) == 0 {
		return nil
	}

	patterns := make([]string, len(ignoredDirs))
	for i, dir := range ignoredDirs {
		patterns[i] = regexp.QuoteMeta(dir)
	}
	pattern := strings.Join(patterns, "|")

	regex, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("failed to compile regex for ignored directories: %w", err)
	}

	r.ignoredDirs = regex
	return nil
}

var skipDirs = sync.OnceValue(func() map[string]struct{} {
	return map[string]struct{}{
		".": {},
		"/": {},
		"":  {},
	}
})

func (*PackageDirectoryMismatchRule) semanticallyEqual(packageName, dirName string) bool {
	normDir := normalizePath(dirName)
	normPkg := normalizePath(packageName)
	return normDir == normPkg || normDir == "go"+normPkg
}

// Apply reports a package name that disagrees with its directory.
func (r *PackageDirectoryMismatchRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	if file.Pkg.IsMain() {
		return nil
	}

	absPath, err := filepath.Abs(file.Name)
	if err != nil {
		return nil
	}

	dirPath := filepath.Dir(absPath)
	dirName := filepath.Base(dirPath)

	if r.ignoredDirs != nil && r.ignoredDirs.MatchString(dirPath) {
		return nil
	}

	if _, skipDir := skipDirs()[dirName]; skipDir {
		return nil
	}

	if dirName == "internal" {
		return nil
	}

	packageName := file.AST.Name.Name

	if r.semanticallyEqual(packageName, dirName) {
		return nil
	}

	if isRootDir(dirPath) {
		return nil
	}

	if file.IsTest() {

		if packageName == "main_test" {
			return nil
		}

		if r.semanticallyEqual(packageName, dirName+"_test") {
			return nil
		}
	}

	failure := fmt.Sprintf("package name %q does not match directory name %q", packageName, dirName)

	if isVersionPath(dirName) {
		parentDirName := filepath.Base(filepath.Dir(dirPath))
		if r.semanticallyEqual(packageName, parentDirName) {
			return nil
		}

		if file.IsTest() {

			if r.semanticallyEqual(packageName, parentDirName+"_test") {
				return nil
			}
		}

		failure = fmt.Sprintf("package name %q does not match directory name %q or parent directory name %q", packageName, dirName, parentDirName)
	}

	return []lint.Failure{
		{
			Failure:    failure,
			Confidence: 1,
			Node:       file.AST.Name,
			Category:   lint.FailureCategoryNaming,
		},
	}
}

func isRootDir(dirPath string) bool {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}

	for _, e := range entries {
		switch e.Name() {
		case "go.mod", ".git":
			return true
		}
	}

	return false
}

// Name returns the revive rule name "package-directory-mismatch".
func (*PackageDirectoryMismatchRule) Name() string {
	return "package-directory-mismatch"
}

var normalizePathReplacer = sync.OnceValue(func() *strings.Replacer { return strings.NewReplacer("-", "", "_", "", ".", "") })

func normalizePath(name string) string {
	return normalizePathReplacer().Replace(name)
}

func isVersionPath(name string) bool {
	if len(name) < 2 || (name[0] != 'v' && name[0] != 'V') {
		return false
	}

	for i := 1; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}

	return true
}
