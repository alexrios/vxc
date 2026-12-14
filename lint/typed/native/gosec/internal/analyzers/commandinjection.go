package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func commandInjection() taint.Config {
	return taint.Config{
		Sources: []taint.Source{

			{Package: "net/http", Name: "Request", Pointer: true},
			{Package: "bufio", Name: "Reader", Pointer: true},
			{Package: "bufio", Name: "Scanner", Pointer: true},

			{Package: "os", Name: "Args", IsFunc: true},
			{Package: "os", Name: "Getenv", IsFunc: true},
		},
		Sinks: []taint.Sink{

			{Package: "os/exec", Method: "Command"},
			{Package: "os/exec", Method: "CommandContext"},
			{Package: "os", Method: "StartProcess"},
			{Package: "syscall", Method: "Exec"},
			{Package: "syscall", Method: "ForkExec"},
			{Package: "syscall", Method: "StartProcess"},
		},
		Sanitizers: []taint.Sanitizer{},
	}
}

func newCommandInjectionAnalyzer(id string, description string) *analysis.Analyzer {
	config := commandInjection()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "CRITICAL"}, &config)
}
