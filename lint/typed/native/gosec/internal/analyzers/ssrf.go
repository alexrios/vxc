package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func ssrf() taint.Config {
	return taint.Config{
		Sources: []taint.Source{

			{Package: "net/http", Name: "Request", Pointer: true},

			{Package: "os", Name: "Args", IsFunc: true},
			{Package: "os", Name: "Getenv", IsFunc: true},

			{Package: "bufio", Name: "Reader", Pointer: true},
			{Package: "bufio", Name: "Scanner", Pointer: true},
		},
		Sinks: []taint.Sink{

			{Package: "net/http", Method: "Get", CheckArgs: []int{0}},
			{Package: "net/http", Method: "Post", CheckArgs: []int{0}},
			{Package: "net/http", Method: "Head", CheckArgs: []int{0}},
			{Package: "net/http", Method: "PostForm", CheckArgs: []int{0}},

			{Package: "net/http", Method: "NewRequest", CheckArgs: []int{1}},
			{Package: "net/http", Method: "NewRequestWithContext", CheckArgs: []int{2}},

			{Package: "net/http", Receiver: "Client", Method: "Do", Pointer: true, CheckArgs: []int{1}},
			{Package: "net/http", Receiver: "Client", Method: "Get", Pointer: true, CheckArgs: []int{1}},
			{Package: "net/http", Receiver: "Client", Method: "Post", Pointer: true, CheckArgs: []int{1}},
			{Package: "net/http", Receiver: "Client", Method: "Head", Pointer: true, CheckArgs: []int{1}},
			{Package: "net", Method: "Dial", CheckArgs: []int{1}},
			{Package: "net", Method: "DialTimeout", CheckArgs: []int{1}},
			{Package: "net", Method: "LookupHost", CheckArgs: []int{0}},
			{Package: "net/http/httputil", Method: "NewSingleHostReverseProxy", CheckArgs: []int{0}},
		},
		Sanitizers: []taint.Sanitizer{},
	}
}

func newSSRFAnalyzer(id string, description string) *analysis.Analyzer {
	config := ssrf()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "HIGH"}, &config)
}
