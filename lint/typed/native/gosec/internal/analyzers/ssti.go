package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func ssti() taint.Config {
	return taint.Config{
		Sources: []taint.Source{

			{Package: "net/http", Name: "Request", Pointer: true},
			{Package: "net/url", Name: "Values"},

			{Package: "os", Name: "Args", IsFunc: true},
			{Package: "os", Name: "Getenv", IsFunc: true},

			{Package: "bufio", Name: "Reader", Pointer: true},
			{Package: "bufio", Name: "Scanner", Pointer: true},
		},
		Sinks: []taint.Sink{

			{Package: "text/template", Receiver: "Template", Method: "Parse", Pointer: true, CheckArgs: []int{1}},

			{
				Package:       "text/template",
				Receiver:      "Template",
				Method:        "Execute",
				Pointer:       true,
				CheckArgs:     []int{2},
				ArgTypeGuards: map[int]string{1: "net/http.ResponseWriter"},
			},
			{
				Package:       "text/template",
				Receiver:      "Template",
				Method:        "ExecuteTemplate",
				Pointer:       true,
				CheckArgs:     []int{3},
				ArgTypeGuards: map[int]string{1: "net/http.ResponseWriter"},
			},
		},
		Sanitizers: []taint.Sanitizer{

			{Package: "html", Method: "EscapeString"},
			{Package: "html/template", Method: "HTMLEscapeString"},
			{Package: "html/template", Method: "JSEscapeString"},
			{Package: "net/url", Method: "QueryEscape"},
			{Package: "net/url", Method: "PathEscape"},

			{Package: "strconv", Method: "Atoi"},
			{Package: "strconv", Method: "Itoa"},
			{Package: "strconv", Method: "ParseInt"},
			{Package: "strconv", Method: "ParseUint"},
			{Package: "strconv", Method: "ParseFloat"},
			{Package: "strconv", Method: "FormatInt"},
			{Package: "strconv", Method: "FormatUint"},
			{Package: "strconv", Method: "FormatFloat"},
		},
	}
}

func newSSTIAnalyzer(id string, description string) *analysis.Analyzer {
	config := ssti()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "CRITICAL"}, &config)
}
