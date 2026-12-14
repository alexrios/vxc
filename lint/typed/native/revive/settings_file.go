package revive

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	goversion "github.com/versatile-sh/vxc/lint/internal/goversion"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/rules"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// SettingsFromFile reads revive's TOML configuration and expands its rule defaults.
func SettingsFromFile(path string) (typedapi.ReviveSettings, error) {
	var s typedapi.ReviveSettings
	confidence := 0.8
	s.Confidence = &confidence
	configured := map[string]typedapi.ReviveRule{}
	var directives map[string]typedapi.ReviveDirective
	var generated bool
	var exclude []string
	var version *goversion.Version
	fields := map[string]any{
		"confidence":            &confidence,
		"errorcode":             &s.ErrorCode,
		"warningcode":           &s.WarningCode,
		"severity":              &s.Severity,
		"enableallrules":        &s.EnableAllRules,
		"enabledefaultrules":    &s.EnableDefaultRules,
		"rule":                  &configured,
		"directive":             &directives,
		"ignoregeneratedheader": &generated,
		"exclude":               &exclude,
		"goversion":             &version,
	}
	if path != "" {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return s, errors.New("cannot read the config file")
		}
		if err := decodeFile(data, fields); err != nil {
			return s, fmt.Errorf("cannot parse the config file: %w", err)
		}
	} else {
		s.Severity = "warning"
	}
	if s.EnableAllRules && s.EnableDefaultRules {
		return s, errors.New("config options enable-all-rules and enable-default-rules cannot be combined")
	}
	var names []string
	switch {
	case s.EnableAllRules:
		names = rules.Names()
	case s.EnableDefaultRules || path == "":
		names = defaults()
	}
	for _, name := range names {
		if _, ok := configured[name]; !ok {
			configured[name] = typedapi.ReviveRule{}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(configured)) {
		rc := configured[name]
		if _, err := exclusions(rc.Exclude); err != nil {
			return s, fmt.Errorf("error in config of rule [%s] : [%w]", name, err)
		}
		rc.Name = name
		if rc.Severity == "" {
			rc.Severity = s.Severity
		}
		s.Rules = append(s.Rules, rc)
	}
	for _, name := range slices.Sorted(maps.Keys(directives)) {
		d := directives[name]
		d.Name = name
		if d.Severity == "" {
			d.Severity = s.Severity
		}
		s.Directives = append(s.Directives, d)
	}
	return s, nil
}

func decodeFile(data []byte, fields map[string]any) error {
	var raw map[string]toml.Primitive
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return err
	}
	seen := map[string]string{}
	for key, v := range raw {
		name := strings.ToLower(strings.ReplaceAll(key, "-", ""))
		field, ok := fields[name]
		if !ok {
			continue
		}
		if other, ok := seen[name]; ok {
			return fmt.Errorf("options %q and %q refer to the same option", other, key)
		}
		seen[name] = key
		if err := md.PrimitiveDecode(v, field); err != nil {
			return err
		}
	}
	return nil
}
