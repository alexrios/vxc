package typedapi

// GocriticSettings are the linters.settings.gocritic keys of golangci-lint that the hosted gocritic reads; Settings
// maps a checker name to its parameters, both matched without regard to case.
type GocriticSettings struct {
	Go             string                    `json:"vxc-go-version,omitempty"`
	DisableAll     bool                      `json:"disable-all"`
	EnabledChecks  []string                  `json:"enabled-checks"`
	EnableAll      bool                      `json:"enable-all"`
	DisabledChecks []string                  `json:"disabled-checks"`
	EnabledTags    []string                  `json:"enabled-tags"`
	DisabledTags   []string                  `json:"disabled-tags"`
	Settings       map[string]map[string]any `json:"settings"`
}
