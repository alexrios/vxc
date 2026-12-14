package typedapi

// ReviveRule is one rules entry of linters.settings.revive.
type ReviveRule struct {
	Name      string   `json:"name"`
	Severity  string   `json:"severity"`
	Disabled  bool     `json:"disabled"`
	Exclude   []string `json:"exclude"`
	Arguments []any    `json:"arguments"`
}

// ReviveDirective is one directives entry of linters.settings.revive.
type ReviveDirective struct {
	Name     string `json:"name"`
	Severity string `json:"severity"`
}

// ReviveSettings are the linters.settings.revive keys of golangci-lint that the hosted revive reads; a nil confidence
// keeps golangci-lint's 0.8.
type ReviveSettings struct {
	Go                 string            `json:"vxc-go-version,omitempty"`
	MaxOpenFiles       int               `json:"max-open-files"`
	ErrorCode          int               `json:"error-code"`
	WarningCode        int               `json:"warning-code"`
	Severity           string            `json:"severity"`
	EnableAllRules     bool              `json:"enable-all-rules"`
	EnableDefaultRules bool              `json:"enable-default-rules"`
	Directives         []ReviveDirective `json:"directives"`
	Confidence         *float64          `json:"confidence"`
	Rules              []ReviveRule      `json:"rules"`
}
