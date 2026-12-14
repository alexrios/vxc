package app

import (
	"fmt"
	"io"

	"github.com/versatile-sh/vxc/lint/internal/misspellcfg"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const gofumptWarning = "level=warning msg=\"[formatter] gofumpt: `extra-rules` is deprecated, please use `extra.group-params` and `extra.clothe-returns` instead.\""

func (d *delegation) configureLinters(as []typedapi.Entry, settings map[string]map[string]any, w io.Writer) ([]typedapi.Entry, int, error) {
	if d == nil {
		return as, 0, nil
	}
	if raw := d.setup.Exhaustive; raw != nil {
		if s, err := typedapi.DecodeSettings[typedapi.ExhaustiveSettings]("exhaustive", raw); err == nil {
			replaceExhaustiveOptions(w, settings["exhaustive"], s)
		}
	}
	if d.setup.GofumptExtraRules {
		fmt.Fprintln(w, gofumptWarning)
	}
	if raw := d.setup.Misspell; raw != nil {
		if s, err := typedapi.DecodeSettings[typedapi.MisspellSettings]("misspell", raw); err == nil {
			if _, _, err := misspellcfg.Normalize(s); err != nil {
				return nil, 0, fmt.Errorf("level=error msg=%q", "[linter] misspell: "+err.Error())
			}
		}
	}
	as, logged := d.setupLinters(as, settings, w)
	if d.setup.GofumptExtraRules {
		fmt.Fprintln(w, gofumptWarning)
	}
	return as, logged, nil
}

func replaceExhaustiveOptions(w io.Writer, opts map[string]any, s typedapi.ExhaustiveSettings) {
	rename := func(old, now string, value any) {
		fmt.Fprintf(w, "level=warning msg=\"[linter] exhaustive: the option '%s' has been replaced by '%s'.\"\n", old, now)
		if opts != nil {
			delete(opts, old)
			opts[now] = value
		}
	}
	if s.ExplicitExhaustiveSwitch {
		rename("explicit-exhaustive-switch", "explicit-exhaustive", true)
	}
	if s.ExplicitExhaustiveMap {
		rename("explicit-exhaustive-map", "explicit-exhaustive", true)
	}
	for i, name := range s.Check {
		if name == "map" {
			fmt.Fprintln(w, `level=warning msg="[linter] exhaustive: the value 'map' has been replaced by 'mapliteral'."`)
			s.Check[i] = "mapliteral"
			if opts != nil {
				opts["check"] = s.Check
			}
		}
	}
	if s.IgnoreEnumMembers != "" {
		rename("ignore-enum-members", "ignore-constants", append(s.IgnoreConstants, s.IgnoreEnumMembers))
	}
	if s.IgnoreEnumTypes != "" {
		rename("ignore-enum-types", "ignore-types", append(s.IgnoreTypes, s.IgnoreEnumTypes))
	}
}
