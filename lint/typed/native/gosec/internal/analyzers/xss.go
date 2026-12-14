package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func xss() taint.Config {
	return taint.Config{
		Sources: []taint.Source{

			{Package: "net/http", Name: "Request", Pointer: true},
			{Package: "net/url", Name: "Values"},

			{Package: "os", Name: "Args", IsFunc: true},

			{Package: "bufio", Name: "Reader", Pointer: true},
			{Package: "bufio", Name: "Scanner", Pointer: true},
		},
		Sinks: []taint.Sink{

			{Package: "net/http", Receiver: "ResponseWriter", Method: "Write"},

			{
				Package:       "fmt",
				Method:        "Fprintf",
				CheckArgs:     []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
				ArgTypeGuards: map[int]string{0: "net/http.ResponseWriter"},
			},
			{
				Package:       "fmt",
				Method:        "Fprint",
				CheckArgs:     []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
				ArgTypeGuards: map[int]string{0: "net/http.ResponseWriter"},
			},
			{
				Package:       "fmt",
				Method:        "Fprintln",
				CheckArgs:     []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
				ArgTypeGuards: map[int]string{0: "net/http.ResponseWriter"},
			},

			{
				Package:       "io",
				Method:        "WriteString",
				CheckArgs:     []int{1},
				ArgTypeGuards: map[int]string{0: "net/http.ResponseWriter"},
			},

			{Package: "html/template", Method: "HTML"},
			{Package: "html/template", Method: "HTMLAttr"},
			{Package: "html/template", Method: "JS"},
			{Package: "html/template", Method: "CSS"},
		},
		Sanitizers: []taint.Sanitizer{

			{Package: "html", Method: "EscapeString"},

			{Package: "html/template", Method: "HTMLEscapeString"},
			{Package: "html/template", Method: "JSEscapeString"},
			{Package: "html/template", Method: "URLQueryEscaper"},

			{Package: "net/url", Method: "QueryEscape"},
			{Package: "net/url", Method: "PathEscape"},

			{Package: "encoding/json", Method: "Marshal"},
			{Package: "encoding/json", Method: "MarshalIndent"},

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

func newXSSAnalyzer(id string, description string) *analysis.Analyzer {
	config := xss()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "MEDIUM"}, &config)
}
