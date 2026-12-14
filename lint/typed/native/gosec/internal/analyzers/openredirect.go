package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func openRedirect() taint.Config {
	return taint.Config{
		Sources: []taint.Source{

			{Package: "net/http", Name: "Request", Pointer: true},
			{Package: "net/url", Name: "URL", Pointer: true},
			{Package: "net/url", Name: "Values"},
		},
		Sinks: []taint.Sink{

			{Package: "net/http", Method: "Redirect", CheckArgs: []int{2}},
		},
		Sanitizers: []taint.Sanitizer{

			{Package: "net/url", Method: "PathEscape"},
			{Package: "net/url", Method: "QueryEscape"},

			{Package: "strconv", Method: "Atoi"},
			{Package: "strconv", Method: "Itoa"},
			{Package: "strconv", Method: "ParseInt"},
			{Package: "strconv", Method: "ParseUint"},
			{Package: "strconv", Method: "FormatInt"},
			{Package: "strconv", Method: "FormatUint"},
		},
	}
}

func newOpenRedirectAnalyzer(id string, description string) *analysis.Analyzer {
	config := openRedirect()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "MEDIUM"}, &config)
}
