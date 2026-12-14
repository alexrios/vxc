package model

import (
	"maps"
	"regexp"
	"slices"
)

// ConfigBuilder implements a configuration builder.
type ConfigBuilder interface {
	SetOverride(override *ConfigOverride)

	GetConfig(cwd string) (Config, error)
}

// DefaultSet defines the default set of rules to enable.
type DefaultSet string

const (
	// DefaultSetAll enables all rules.
	DefaultSetAll DefaultSet = "all"

	// DefaultSetNone disables all rules.
	DefaultSetNone DefaultSet = "none"

	// DefaultSetBasic enables a basic set of rules.
	DefaultSetBasic DefaultSet = "basic"

	// DefaultDefaultSet is the default set of rules to enable.
	DefaultDefaultSet = DefaultSetBasic
)

// DefaultSetToRules maps default sets to the corresponding rule sets.
var DefaultSetToRules = map[DefaultSet]RuleSet{
	DefaultSetAll:  AllRules,
	DefaultSetNone: {},
	DefaultSetBasic: func() RuleSet {
		return RuleSet{}.Add(
			PkgDocRule,
			SinglePkgDocRule,
			StartWithNameRule,
			DeprecatedRule,
		)
	}(),
}

// DefaultSetValues holds the valid values for DefaultSet.
var DefaultSetValues = func() []DefaultSet {
	values := slices.Collect(maps.Keys(DefaultSetToRules))
	slices.Sort(values)
	return values
}()

// ConfigOverride represents a configuration override.
type ConfigOverride struct {
	ConfigFilePath *string

	Include []*regexp.Regexp

	Exclude []*regexp.Regexp

	Default *DefaultSet

	Enable *RuleSet

	Disable *RuleSet
}

// NewConfigOverride returns a new config override instance.
func NewConfigOverride() *ConfigOverride {
	return &ConfigOverride{}
}

// Config provides analyzer configuration.
type Config interface {
	GetCWD() string

	GetConfigFilePath() string

	IsAnyRuleApplicable(RuleSet) bool

	IsPathApplicable(path string) bool

	GetRuleOptions() *RuleOptions
}

// RuleOptions represents individual linter rule configurations.
type RuleOptions struct {
	MaxLenLength                     uint
	MaxLenIncludeTests               bool
	MaxLenIgnorePatterns             []*regexp.Regexp
	PkgDocIncludeTests               bool
	SinglePkgDocIncludeTests         bool
	RequirePkgDocIncludeTests        bool
	RequireDocIncludeTests           bool
	RequireDocIgnoreExported         bool
	RequireDocIgnoreUnexported       bool
	StartWithNameIncludeTests        bool
	StartWithNameIncludeUnexported   bool
	RequireStdlibDoclinkIncludeTests bool
	NoUnusedLinkIncludeTests         bool
}
