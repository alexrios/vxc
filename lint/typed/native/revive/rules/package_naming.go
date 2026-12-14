package rules

import (
	"errors"
	"fmt"
	"go/ast"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	gopackages "golang.org/x/tools/go/packages"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/naming"
)

var defaultBadNames = sync.OnceValue(func() map[string]struct{} {
	return map[string]struct{}{
		"common":     {},
		"interface":  {},
		"interfaces": {},
		"misc":       {},
		"type":       {},
		"types":      {},
		"util":       {},
		"utils":      {},
	}
})

var extraBadNames = sync.OnceValue(func() map[string]struct{} {
	return map[string]struct{}{
		"api":           {},
		"helpers":       {},
		"miscellaneous": {},
		"models":        {},
		"shared":        {},
		"utilities":     {},
	}
})

var commonStdNames = sync.OnceValue(func() map[string]string {
	return map[string]string{
		"bytes":    "bytes",
		"bufio":    "bufio",
		"flag":     "flag",
		"context":  "context",
		"errors":   "errors",
		"filepath": "path/filepath",
		"fmt":      "fmt",
		"http":     "net/http",
		"io":       "io",
		"ioutil":   "io/ioutil",
		"json":     "encoding/json",
		"log":      "log",
		"math":     "math",
		"net":      "net",
		"os":       "os",
		"strconv":  "strconv",
		"reflect":  "reflect",
		"regexp":   "regexp",
		"runtime":  "runtime",
		"sort":     "sort",
		"strings":  "strings",
		"sync":     "sync",
		"time":     "time",
		"url":      "net/url",
	}
})

var nonPublicPackageSegments = sync.OnceValue(func() map[string]struct{} {
	return map[string]struct{}{
		"internal": {},
		"vendor":   {},
	}
})

var forbiddenTopLevelNames = sync.OnceValue(func() map[string]struct{} {
	return map[string]struct{}{
		"pkg": {},
	}
})

// PackageNamingRule checks package names for style and naming conflicts.
type PackageNamingRule struct {
	skipConventionNameCheck  bool
	conventionNameCheckRegex *regexp.Regexp

	skipTopLevelCheck bool

	skipDefaultBadNameCheck bool
	checkExtraBadName       bool
	userDefinedBadNames     map[string]struct{}

	skipCollisionWithCommonStd bool

	checkCollisionWithAllStd bool

	allStdNames map[string]string

	alreadyCheckedNames sync.Map
}

var _ lint.ConfigurableRule = (*PackageNamingRule)(nil)

// Configure sets naming conventions, disallowed names and standard library collision checks.
func (r *PackageNamingRule) Configure(arguments lint.Arguments) error {
	r.alreadyCheckedNames.Clear()
	r.skipConventionNameCheck = false
	r.conventionNameCheckRegex = nil
	r.skipTopLevelCheck = false
	r.skipDefaultBadNameCheck = false
	r.checkExtraBadName = false
	r.userDefinedBadNames = nil
	r.skipCollisionWithCommonStd = false
	r.checkCollisionWithAllStd = false

	if len(arguments) == 0 {
		return nil
	}

	if len(arguments) > 1 {
		return fmt.Errorf("invalid arguments to the package-naming rule: expected at most 1 argument, but got %d", len(arguments))
	}

	args, ok := arguments[0].(map[string]any)
	if !ok {
		return fmt.Errorf("invalid argument to the package-naming rule: expecting a k,v map, but got %T", arguments[0])
	}

	for k, v := range args {
		switch {
		case isRuleOption(k, "skipConventionNameCheck"):
			r.skipConventionNameCheck, ok = v.(bool)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting skipConventionNameCheck to be a boolean, but got %T", v)
			}
		case isRuleOption(k, "conventionNameCheckRegex"):
			regexStr, ok := v.(string)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting conventionNameCheckRegex to be a string, but got %T", v)
			}
			if regexStr == "" {
				return errors.New("invalid argument to the package-naming rule: conventionNameCheckRegex cannot be an empty string")
			}
			regex, err := regexp.Compile(regexStr)
			if err != nil {
				return fmt.Errorf("invalid argument to the package-naming rule: invalid regex for conventionNameCheckRegex: %w", err)
			}
			r.conventionNameCheckRegex = regex
		case isRuleOption(k, "skipTopLevelCheck"):
			r.skipTopLevelCheck, ok = v.(bool)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting skipTopLevelCheck to be a boolean, but got %T", v)
			}
		case isRuleOption(k, "skipDefaultBadNameCheck"):
			r.skipDefaultBadNameCheck, ok = v.(bool)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting skipDefaultBadNameCheck to be a boolean, but got %T", v)
			}
		case isRuleOption(k, "checkExtraBadName"):
			r.checkExtraBadName, ok = v.(bool)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting checkExtraBadName to be a boolean, but got %T", v)
			}
		case isRuleOption(k, "userDefinedBadNames"):
			userDefinedBadNames, ok := v.([]any)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting userDefinedBadNames of type slice of strings, but got %T", v)
			}
			for i, name := range userDefinedBadNames {
				if r.userDefinedBadNames == nil {
					r.userDefinedBadNames = map[string]struct{}{}
				}
				n, ok := name.(string)
				if !ok {
					return fmt.Errorf("invalid argument to the package-naming rule: expecting element %d of userDefinedBadNames to be a string, but got %v(%T)", i, name, name)
				}
				if n == "" {
					return fmt.Errorf("invalid argument to the package-naming rule: userDefinedBadNames cannot contain empty string (index %d)", i)
				}
				r.userDefinedBadNames[strings.ToLower(n)] = struct{}{}
			}
		case isRuleOption(k, "skipCollisionWithCommonStd"):
			r.skipCollisionWithCommonStd, ok = v.(bool)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting skipCollisionWithCommonStd to be a boolean, but got %T", v)
			}
		case isRuleOption(k, "checkCollisionWithAllStd"):
			r.checkCollisionWithAllStd, ok = v.(bool)
			if !ok {
				return fmt.Errorf("invalid argument to the package-naming rule: expecting checkCollisionWithAllStd to be a boolean, but got %T", v)
			}
		}
	}

	if r.skipConventionNameCheck && r.conventionNameCheckRegex != nil {
		return errors.New("invalid configuration for package-naming rule: skipConventionNameCheck and conventionNameCheckRegex cannot be both set")
	}

	if r.skipCollisionWithCommonStd && r.checkCollisionWithAllStd {
		return errors.New("invalid configuration for package-naming rule: skipCollisionWithCommonStd and checkCollisionWithAllStd cannot be both set")
	}

	if r.checkCollisionWithAllStd && r.allStdNames == nil {
		pkgs, err := gopackages.Load(nil, "std")
		if err != nil {
			return fmt.Errorf("load std packages: %w", err)
		}

		r.allStdNames = map[string]string{}
		for _, pkg := range pkgs {
			if isNonPublicPackage(pkg.PkgPath) {
				continue
			}
			if existingPath, ok := r.allStdNames[pkg.Name]; !ok || pkg.PkgPath < existingPath {
				r.allStdNames[pkg.Name] = pkg.PkgPath
			}
		}
	}

	return nil
}

func isNonPublicPackage(path string) bool {
	for p := range strings.SplitSeq(path, "/") {
		if _, ok := nonPublicPackageSegments()[p]; ok {
			return true
		}
	}
	return false
}

// Apply reports package names that violate the selected conventions.
func (r *PackageNamingRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure
	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	fileDir := filepath.Dir(file.Name)

	if _, loaded := r.alreadyCheckedNames.LoadOrStore(fileDir, struct{}{}); loaded {
		return failures
	}

	node := file.AST.Name
	pkgName := node.Name
	pkgNameWithoutTestSuffix := strings.TrimSuffix(pkgName, "_test")

	if r.conventionNameCheckRegex != nil {
		if !r.conventionNameCheckRegex.MatchString(pkgNameWithoutTestSuffix) {
			onFailure(r.pkgNameFailure(node, "package name %q doesn't match the convention defined by conventionNameCheckRegex", pkgName))
			return failures
		}
	} else if !r.skipConventionNameCheck {

		if strings.Contains(pkgNameWithoutTestSuffix, "_") {
			onFailure(r.pkgNameFailure(node, "don't use package name %q that contains an underscore", pkgName))
			return failures
		}
		if naming.HasUpperCaseLetter(pkgNameWithoutTestSuffix) {
			onFailure(r.pkgNameFailure(node, "don't use package name %q that contains MixedCaps", pkgName))
			return failures
		}
	}

	pkgNameLower := strings.ToLower(pkgName)
	if !r.skipTopLevelCheck {
		if _, ok := forbiddenTopLevelNames()[pkgNameLower]; ok && filepath.Base(fileDir) != pkgName {
			onFailure(r.pkgNameFailure(node, "don't use %q as a root level package name", pkgName))
			return failures
		}
	}

	if !r.skipDefaultBadNameCheck {
		if _, ok := defaultBadNames()[pkgNameLower]; ok {
			onFailure(r.pkgNameFailure(node, "don't use %q because it is a bad package name according to https://go.dev/blog/package-names#bad-package-names", pkgName))
			return failures
		}
	}

	if r.checkExtraBadName {
		if _, ok := extraBadNames()[pkgNameLower]; ok {
			onFailure(r.pkgNameFailure(node, "don't use %q because it is a bad package name (extra)", pkgName))
			return failures
		}
	}

	if r.userDefinedBadNames != nil {
		if _, ok := r.userDefinedBadNames[pkgNameLower]; ok {
			onFailure(r.pkgNameFailure(node, "don't use %q because it is a bad package name (user-defined)", pkgName))
			return failures
		}
	}

	if r.checkCollisionWithAllStd {

		if std, ok := r.allStdNames[pkgNameLower]; ok {
			onFailure(r.pkgNameFailure(node, "don't use %q because it conflicts with Go standard library package %q", pkgName, std))
		}
	} else if !r.skipCollisionWithCommonStd {
		if std, ok := commonStdNames()[pkgNameLower]; ok {
			onFailure(r.pkgNameFailure(node, "don't use %q because it conflicts with common Go standard library package %q", pkgName, std))
		}
	}

	return failures
}

// Name returns the revive rule name "package-naming".
func (*PackageNamingRule) Name() string {
	return "package-naming"
}

func (*PackageNamingRule) pkgNameFailure(node ast.Node, msg string, args ...any) lint.Failure {
	return lint.Failure{
		Failure:    fmt.Sprintf(msg, args...),
		Confidence: 1,
		Node:       node,
		Category:   lint.FailureCategoryNaming,
	}
}
