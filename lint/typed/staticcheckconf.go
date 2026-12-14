package typed

import (
	"slices"

	"github.com/versatile-sh/vxc/tools/staticcheck/config"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// StaticcheckConfig builds the staticcheck config a run reads from m instead of a staticcheck.conf file, as golangci-lint
// does; a key m omits keeps staticcheck's default. It returns the settings it read and changes no global state.
func StaticcheckConfig(m map[string]any) (typedapi.StaticcheckSettings, *config.Config, error) {
	s, err := typedapi.DecodeSettings[typedapi.StaticcheckSettings]("staticcheck", m)
	if err != nil {
		return s, nil, err
	}
	return s, &config.Config{
		Checks:                  slices.Clone(config.DefaultConfig.Checks),
		Initialisms:             orDefault(s.Initialisms, config.DefaultConfig.Initialisms),
		DotImportWhitelist:      orDefault(s.DotImportWhitelist, config.DefaultConfig.DotImportWhitelist),
		HTTPStatusCodeWhitelist: orDefault(s.HTTPStatusCodeWhitelist, config.DefaultConfig.HTTPStatusCodeWhitelist),
	}, nil
}

func orDefault(v, def []string) []string {
	if v == nil {
		return slices.Clone(def)
	}
	return v
}
