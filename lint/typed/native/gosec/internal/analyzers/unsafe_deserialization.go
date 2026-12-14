package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func unsafeDeserialization() taint.Config {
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

			{Package: "encoding/gob", Method: "NewDecoder", CheckArgs: []int{0}},

			{Package: "gopkg.in/yaml.v2", Method: "Unmarshal", CheckArgs: []int{0}},

			{Package: "gopkg.in/yaml.v2", Method: "NewDecoder", CheckArgs: []int{0}},

			{Package: "encoding/xml", Method: "NewDecoder", CheckArgs: []int{0}},
			{Package: "encoding/xml", Method: "Unmarshal", CheckArgs: []int{0}},
		},
		Sanitizers: []taint.Sanitizer{

			{Package: "io", Method: "LimitReader"},

			{Package: "strconv", Method: "Atoi"},
			{Package: "strconv", Method: "Itoa"},
			{Package: "strconv", Method: "ParseInt"},
			{Package: "strconv", Method: "ParseUint"},
			{Package: "strconv", Method: "ParseFloat"},
		},
	}
}

func newUnsafeDeserializationAnalyzer(id string, description string) *analysis.Analyzer {
	config := unsafeDeserialization()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "HIGH"}, &config)
}
