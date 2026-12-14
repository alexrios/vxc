package analyzers

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/taint"
)

func smtpInjection() taint.Config {
	return taint.Config{
		Sources: []taint.Source{

			{Package: "net/http", Name: "Request", Pointer: true},
			{Package: "net/url", Name: "URL", Pointer: true},
			{Package: "net/url", Name: "Values"},
			{Package: "bufio", Name: "Reader", Pointer: true},
			{Package: "bufio", Name: "Scanner", Pointer: true},

			{Package: "os", Name: "Args", IsFunc: true},
			{Package: "os", Name: "Getenv", IsFunc: true},
		},
		Sinks: []taint.Sink{

			{Package: "net/smtp", Method: "SendMail", CheckArgs: []int{2, 3}},

			{Package: "net/smtp", Receiver: "Client", Method: "Mail", Pointer: true, CheckArgs: []int{1}},
			{Package: "net/smtp", Receiver: "Client", Method: "Rcpt", Pointer: true, CheckArgs: []int{1}},
		},
		Sanitizers: []taint.Sanitizer{

			{Package: "net/mail", Method: "ParseAddress"},
			{Package: "net/mail", Method: "ParseAddressList"},

			{Package: "net/mail", Receiver: "AddressParser", Method: "Parse", Pointer: true},
			{Package: "net/mail", Receiver: "AddressParser", Method: "ParseList", Pointer: true},
		},
	}
}

func newSMTPInjectionAnalyzer(id string, description string) *analysis.Analyzer {
	config := smtpInjection()
	return taint.NewGosecAnalyzer(&taint.RuleInfo{ID: id, Description: description, Severity: "HIGH"}, &config)
}
