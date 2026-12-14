package config

import (
	"path/filepath"
	"regexp"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/model"
)

type config struct {
	cwd string

	configFilePath string

	includeAsRegexp []*regexp.Regexp
	excludeAsRegexp []*regexp.Regexp
	rulesToApply    model.RuleSet
	options         *model.RuleOptions
}

func (c *config) GetConfigFilePath() string {
	return c.configFilePath
}

func (c *config) GetCWD() string {
	return c.cwd
}

func (c *config) IsAnyRuleApplicable(rs model.RuleSet) bool {
	return c.rulesToApply.HasCommonsWith(rs)
}

func (c *config) IsPathApplicable(path string) bool {
	p, err := filepath.Rel(c.cwd, path)
	if err != nil {
		p = path
	}

	asUnixPath := filepath.ToSlash(p)

	for _, re := range c.excludeAsRegexp {
		if re.MatchString(asUnixPath) {
			return false
		}
	}
	if c.includeAsRegexp == nil {
		return true
	}
	for _, re := range c.includeAsRegexp {
		if re.MatchString(asUnixPath) {
			return true
		}
	}
	return false
}

func (c *config) GetRuleOptions() *model.RuleOptions {
	return c.options
}
