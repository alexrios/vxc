package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func formParsingLimits() taint.Config {
	return taint.Config{
		Sources: []taint.Source{
			{Package: "net/http", Name: "Request", Pointer: true},
		},
		Sinks: []taint.Sink{

			{Package: "net/http", Receiver: "Request", Method: "ParseMultipartForm", Pointer: true, CheckArgs: []int{0}},
		},
		Sanitizers: []taint.Sanitizer{},
	}
}

func newFormParsingLimitAnalyzer(id string, description string) *analysis.Analyzer {
	config := formParsingLimits()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "MEDIUM"}, &config)
}
