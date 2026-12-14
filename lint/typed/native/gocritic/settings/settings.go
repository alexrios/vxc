// Package settings selects go-critic checkers and validates their parameters.
package settings

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/go-critic/go-critic/linter"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

var gocriticOffByDefault = []string{linter.ExperimentalTag, linter.OpinionatedTag, linter.PerformanceTag}

// Override pairs a selected checker parameter with its configured value.
type Override struct {
	Param *linter.CheckerParam
	Value any
}

func isDefaultEnabled(info *linter.CheckerInfo) bool {
	for _, tag := range gocriticOffByDefault {
		if info.HasTag(tag) {
			return false
		}
	}
	return !info.HasTag("security")
}

func hasAnyTag(info *linter.CheckerInfo, tags []string) bool {
	for _, tag := range tags {
		if info.HasTag(tag) {
			return true
		}
	}
	return false
}

// SettingsError carries the settings diagnostic for both vxlint and golangci-lint read-through.
type SettingsError struct {
	message  string
	Golangci string
}

// Error returns the diagnostic vxlint prints.
func (e *SettingsError) Error() string { return e.message }

func validateGocriticOptions(s typedapi.GocriticSettings, knownChecks map[string]*linter.CheckerInfo, knownLower map[string]*linter.CheckerInfo, knownTags map[string]bool) error {
	switch {
	case s.EnableAll && s.DisableAll:
		return errors.New("choose either enable-all or disable-all")
	case s.EnableAll && len(s.EnabledTags) > 0:
		return errors.New("enabled-tags is redundant with enable-all")
	case s.EnableAll && len(s.EnabledChecks) > 0:
		return errors.New("enabled-checks is redundant with enable-all")
	case s.DisableAll && len(s.DisabledTags) > 0:
		return errors.New("disabled-tags is redundant with disable-all")
	case s.DisableAll && len(s.DisabledChecks) > 0:
		return errors.New("disabled-checks is redundant with disable-all")
	case s.DisableAll && len(s.EnabledTags) == 0 && len(s.EnabledChecks) == 0:
		return &SettingsError{
			message:  "disable-all requires enabled-tags or enabled-checks",
			Golangci: "all checks were disabled, but no one check was enabled: at least one must be enabled",
		}
	}

	for _, tag := range s.EnabledTags {
		if !knownTags[tag] {
			return &SettingsError{
				message:  fmt.Sprintf("unknown checker tag %q in enabled-tags", tag),
				Golangci: fmt.Sprintf("enabled tag %q doesn't exist, see gocritic's documentation", tag),
			}
		}
	}
	for _, tag := range s.DisabledTags {
		if !knownTags[tag] {
			return &SettingsError{
				message:  fmt.Sprintf("unknown checker tag %q in disabled-tags", tag),
				Golangci: fmt.Sprintf("disabled tag %q doesn't exist, see gocritic's documentation", tag),
			}
		}
	}
	for _, tag := range s.EnabledTags {
		if slices.Contains(s.DisabledTags, tag) {
			return fmt.Errorf("checker tag %q appears in both enabled-tags and disabled-tags", tag)
		}
	}

	for _, name := range s.EnabledChecks {
		if knownChecks[name] == nil {
			return fmt.Errorf("unknown checker %q in enabled-checks", name)
		}
	}
	for _, name := range s.DisabledChecks {
		if knownChecks[name] == nil {
			return fmt.Errorf("unknown checker %q in disabled-checks", name)
		}
	}
	for _, name := range s.EnabledChecks {
		if slices.Contains(s.DisabledChecks, name) {
			return fmt.Errorf("checker %q appears in both enabled-checks and disabled-checks", name)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(s.Settings)) {
		lc := strings.ToLower(name)
		if knownLower[lc] == nil {
			return fmt.Errorf("unknown checker %q in settings", name)
		}
	}
	return nil
}

func gocriticWarning(w io.Writer, msg string) {
	if w != nil {
		fmt.Fprintf(w, "level=warning msg=%q\n", "[linters_context] "+msg)
	}
}

// Select validates the settings and returns enabled checkers in catalog order.
func Select(s typedapi.GocriticSettings, all []*linter.CheckerInfo, warn io.Writer) ([]*linter.CheckerInfo, error) {
	knownChecks := make(map[string]*linter.CheckerInfo, len(all))
	knownLower := make(map[string]*linter.CheckerInfo, len(all))
	knownTags := make(map[string]bool)
	for _, info := range all {
		knownChecks[info.Name] = info
		knownLower[strings.ToLower(info.Name)] = info
		for _, tag := range info.Tags {
			knownTags[tag] = true
		}
	}

	if err := validateGocriticOptions(s, knownChecks, knownLower, knownTags); err != nil {
		return nil, err
	}

	active := make(map[string]bool, len(all))
	switch {
	case s.DisableAll:
	case s.EnableAll:
		for _, info := range all {
			active[info.Name] = true
		}
	default:
		for _, info := range all {
			if isDefaultEnabled(info) {
				active[info.Name] = true
			}
		}
	}

	if len(s.EnabledTags) > 0 {
		for _, info := range all {
			if hasAnyTag(info, s.EnabledTags) {
				active[info.Name] = true
			}
		}
	}
	for _, name := range s.EnabledChecks {
		if active[name] {
			gocriticWarning(warn, fmt.Sprintf("gocritic: no need to enable check %q: it's already enabled", name))
		}
		active[name] = true
	}
	if len(s.DisabledTags) > 0 {
		for _, info := range all {
			if hasAnyTag(info, s.DisabledTags) {
				delete(active, info.Name)
			}
		}
	}
	for _, name := range s.DisabledChecks {
		if !active[name] {
			gocriticWarning(warn, fmt.Sprintf("gocritic: no need to disable check %q: it's already disabled", name))
		}
		delete(active, name)
	}

	selected := make([]*linter.CheckerInfo, 0, len(active))
	for _, info := range all {
		if active[info.Name] {
			selected = append(selected, info)
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("no checkers selected, enable at least one")
	}
	return selected, nil
}

func normalizeParamValue(checkName, paramName string, defaultVal, raw any) (any, error) {
	switch defaultVal.(type) {
	case int:
		switch v := raw.(type) {
		case int:
			return v, nil
		case int8:
			return int(v), nil
		case int16:
			return int(v), nil
		case int32:
			return int(v), nil
		case int64:
			if v >= math.MinInt && v <= math.MaxInt {
				return int(v), nil
			}
		case float64:
			limit := -float64(math.MinInt)
			if v >= -limit && v < limit && math.Trunc(v) == v {
				return int(v), nil
			}
		}
		return nil, fmt.Errorf("checker %s parameter %s: got %v (%T), want an integer in Go int range", checkName, paramName, raw, raw)
	case bool:
		v, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("checker %s config param %s: got %T, want a boolean", checkName, paramName, raw)
		}
		return v, nil
	case string:
		v, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("checker %s config param %s: got %T, want a string", checkName, paramName, raw)
		}
		if checkName == "ruleguard" && paramName == "rules" && strings.Contains(v, "${") {
			return nil, fmt.Errorf("checker %s config param %s: ${base-path} and ${config-path} placeholders are resolved only in a .golangci.yml read directly", checkName, paramName)
		}
		return v, nil
	default:
		return raw, nil
	}
}

// Params resolves overrides without changing the checker catalog.
func Params(s typedapi.GocriticSettings, infos []*linter.CheckerInfo, warn io.Writer) ([]Override, error) {
	if len(s.Settings) == 0 {
		return nil, nil
	}
	enabledByLower := make(map[string]*linter.CheckerInfo, len(infos))
	for _, info := range infos {
		enabledByLower[strings.ToLower(info.Name)] = info
	}

	var resolved []Override
	for _, checkKey := range slices.Sorted(maps.Keys(s.Settings)) {
		info := enabledByLower[strings.ToLower(checkKey)]
		if info == nil {
			gocriticWarning(warn, checkKey+`: settings were provided for disabled check "gocritic"`)
			continue
		}
		paramByLower := make(map[string]string, len(info.Params))
		for k := range info.Params {
			paramByLower[strings.ToLower(k)] = k
		}
		cfgMap := s.Settings[checkKey]
		for _, paramKey := range slices.Sorted(maps.Keys(cfgMap)) {
			canon, ok := paramByLower[strings.ToLower(paramKey)]
			if !ok {
				if len(info.Params) == 0 {
					return nil, fmt.Errorf("cannot set parameter %q on checker %q because it takes no parameters", paramKey, info.Name)
				}
				existing := slices.Sorted(maps.Keys(info.Params))
				return nil, fmt.Errorf("unknown parameter %q for checker %q (available: %s)", paramKey, info.Name, strings.Join(existing, ", "))
			}
			cp := info.Params[canon]
			val, err := normalizeParamValue(info.Name, canon, cp.Value, cfgMap[paramKey])
			if err != nil {
				return nil, err
			}
			resolved = append(resolved, Override{Param: cp, Value: val})
		}
	}
	return resolved, nil
}
