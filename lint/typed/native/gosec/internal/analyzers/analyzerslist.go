// Package analyzers holds the gosec analyzers that run on the SSA form.
package analyzers

import "golang.org/x/tools/go/analysis"

type definition struct {
	id, description string
	create          func(id string, description string) *analysis.Analyzer
}

func definitions() []definition {
	return []definition{
		{"G113", "HTTP request smuggling via conflicting headers or bare LF in body parsing", newRequestSmugglingAnalyzer},
		{"G115", "Type conversion which leads to integer overflow", newConversionOverflowAnalyzer},
		{"G118", "Context propagation failure leading to goroutine/resource leaks", newContextPropagationAnalyzer},
		{"G119", "Unsafe redirect policy may propagate sensitive headers", newRedirectHeaderPropagationAnalyzer},
		{"G120", "Unbounded form parsing in HTTP handlers can cause memory exhaustion", newFormParsingLimitAnalyzer},
		{"G121", "Unsafe CrossOriginProtection bypass patterns", newCORSBypassPatternAnalyzer},
		{"G122", "Filesystem TOCTOU race risk in filepath.Walk/WalkDir callbacks", newWalkSymlinkRaceAnalyzer},
		{"G123", "TLS resumption may bypass VerifyPeerCertificate when VerifyConnection is unset", newTLSResumptionVerifyPeerAnalyzer},
		{"G124", "Insecure HTTP cookie configuration missing Secure, HttpOnly, or SameSite attributes", newInsecureCookieAnalyzer},
		{"G602", "Possible slice bounds out of range", newSliceBoundsAnalyzer},
		{"G407", "Use of hardcoded IV/nonce for encryption", newHardCodedNonce},
		{"G408", "Stateful misuse of ssh.PublicKeyCallback leading to auth bypass", newSSHCallbackAnalyzer},
		{"G701", "SQL injection via taint analysis", newSQLInjectionAnalyzer},
		{"G702", "Command injection via taint analysis", newCommandInjectionAnalyzer},
		{"G703", "Path traversal via taint analysis", newPathTraversalAnalyzer},
		{"G704", "SSRF via taint analysis", newSSRFAnalyzer},
		{"G705", "XSS via taint analysis", newXSSAnalyzer},
		{"G706", "Log injection via taint analysis", newLogInjectionAnalyzer},
		{"G707", "SMTP command/header injection via taint analysis", newSMTPInjectionAnalyzer},
		{"G708", "Server-side template injection via taint analysis", newSSTIAnalyzer},
		{"G709", "Unsafe deserialization of untrusted data via taint analysis", newUnsafeDeserializationAnalyzer},
		{"G710", "Open redirect via taint analysis", newOpenRedirectAnalyzer},
	}
}

// Generate returns the SSA analyzers that no filter turns off, in gosec's order; a filter returns true for the ids it
// turns off.
func Generate(filters ...func(string) bool) []*analysis.Analyzer {
	var out []*analysis.Analyzer
	for _, d := range definitions() {
		if !filtered(d.id, filters) {
			out = append(out, d.create(d.id, d.description))
		}
	}
	return out
}

func filtered(id string, filters []func(string) bool) bool {
	for _, f := range filters {
		if f(id) {
			return true
		}
	}
	return false
}
