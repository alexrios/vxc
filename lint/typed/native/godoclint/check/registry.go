// Package check provides a registry of checkers.
package check

import (
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/deprecated"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/maxlen"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/nounusedlink"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/pkgdoc"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/requiredoc"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/startwithname"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/stdlibdoclink"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
)

// Registry implements a registry of rules.
type Registry struct {
	checkers     map[model.Checker]struct{}
	coveredRules model.RuleSet
}

// NewRegistry returns a new rule registry instance.
func NewRegistry(checkers ...model.Checker) *Registry {
	registry := Registry{
		checkers: make(map[model.Checker]struct{}, len(checkers)+10),
	}
	for _, c := range checkers {
		registry.Add(c)
	}
	return &registry
}

// NewPopulatedRegistry returns a registry with all supported rules registered.
func NewPopulatedRegistry() *Registry {
	return NewRegistry(
		maxlen.NewMaxLenChecker(),
		pkgdoc.NewPkgDocChecker(),
		requiredoc.NewRequireDocChecker(),
		startwithname.NewStartWithNameChecker(),
		nounusedlink.NewNoUnusedLinkChecker(),
		deprecated.NewDeprecatedChecker(),
		stdlibdoclink.NewStdlibDoclinkChecker(),
	)
}

// Add implements the corresponding interface method.
func (r *Registry) Add(checker model.Checker) {
	if _, ok := r.checkers[checker]; ok {
		return
	}
	r.coveredRules = r.coveredRules.Merge(checker.GetCoveredRules())
	r.checkers[checker] = struct{}{}
}

// List implements the corresponding interface method.
func (r *Registry) List() []model.Checker {
	all := make([]model.Checker, 0, len(r.checkers))
	for c := range r.checkers {
		all = append(all, c)
	}
	return all
}

// GetCoveredRules implements the corresponding interface method.
func (r *Registry) GetCoveredRules() model.RuleSet {
	return r.coveredRules
}
