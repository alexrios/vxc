package typedapi

// TestifylintSettings are the linters.settings.testifylint keys of golangci-lint that the hosted testifylint reads;
// nil keeps golangci-lint's default.
type TestifylintSettings struct {
	EnableAll   bool     `json:"enable-all"`
	DisableAll  bool     `json:"disable-all"`
	Enable      []string `json:"enable"`
	Disable     []string `json:"disable"`
	BoolCompare struct {
		IgnoreCustomTypes bool `json:"ignore-custom-types"`
	} `json:"bool-compare"`
	ExpectedActual struct {
		Pattern string `json:"pattern"`
	} `json:"expected-actual"`
	Formatter struct {
		CheckFormatString *bool `json:"check-format-string"`
		RequireFFuncs     bool  `json:"require-f-funcs"`
		RequireStringMsg  *bool `json:"require-string-msg"`
	} `json:"formatter"`
	GoRequire struct {
		IgnoreHTTPHandlers bool `json:"ignore-http-handlers"`
	} `json:"go-require"`
	RequireError struct {
		FnPattern string `json:"fn-pattern"`
	} `json:"require-error"`
	SuiteExtraAssertCall struct {
		Mode string `json:"mode"`
	} `json:"suite-extra-assert-call"`
}

// TestifylintError is a testifylint checker that fails to build from its settings.
type TestifylintError struct{ Err error }

// Error is the construction error of the checker.
func (e *TestifylintError) Error() string { return e.Err.Error() }
