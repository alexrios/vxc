// Package config holds the revive rule configuration helpers.
package config

import "strings"

// NormalizeOption returns an option name lowercased and without hyphens, so that the camelCase, kebab-case,
// and lowercase spellings of an option all map to the same value.
func NormalizeOption(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "-", ""))
}
