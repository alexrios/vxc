package core

import (
	"fmt"
	"strings"
)

// Globals is the configuration key of the global options.
const Globals = "global"

// GlobalOption names a global option.
type GlobalOption string

const (
	// Nosec makes the analyzer ignore the #nosec annotations.
	Nosec       GlobalOption = "nosec"
	showIgnored GlobalOption = "show-ignored"
	// Audit turns on the checks of the audit mode.
	Audit                     GlobalOption = "audit"
	noSecAlternative          GlobalOption = "#nosec"
	noSecRequireRules         GlobalOption = "nosec-require-rules"
	noSecRequireJustification GlobalOption = "nosec-require-justification"
)

func noSecTag(tag string) string {
	return "#" + strings.TrimPrefix(tag, "#")
}

// Config is the configuration of the rules, by rule id, and of the global options under Globals.
type Config map[string]any

// NewConfig returns a configuration with no options set.
func NewConfig() Config {
	cfg := make(Config)
	cfg[Globals] = make(map[GlobalOption]string)
	return cfg
}

// Get returns the configuration of section.
func (c Config) Get(section string) (any, error) {
	settings, found := c[section]
	if !found {
		return nil, fmt.Errorf("section %s not in configuration", section)
	}
	return settings, nil
}

// Set sets the configuration of section.
func (c Config) Set(section string, value any) {
	c[section] = value
}

// GetGlobal returns the value of a global option.
func (c Config) GetGlobal(option GlobalOption) (string, error) {
	if globals, ok := c[Globals]; ok {
		if settings, ok := globals.(map[GlobalOption]string); ok {
			if value, ok := settings[option]; ok {
				return value, nil
			}
			return "", fmt.Errorf("global setting for %s not found", option)
		}
	}
	return "", fmt.Errorf("no global config options found")
}

// SetGlobal sets a global option.
func (c Config) SetGlobal(option GlobalOption, value string) {
	if globals, ok := c[Globals]; ok {
		if settings, ok := globals.(map[GlobalOption]string); ok {
			settings[option] = value
		}
	}
}

// IsGlobalEnabled reports whether a global option is true or enabled.
func (c Config) IsGlobalEnabled(option GlobalOption) (bool, error) {
	value, err := c.GetGlobal(option)
	if err != nil {
		return false, err
	}
	return value == "true" || value == "enabled", nil
}
