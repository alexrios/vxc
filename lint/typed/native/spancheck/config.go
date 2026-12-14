package spancheck

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
)

type check int

const (
	endCheck check = iota

	setStatusCheck

	recordErrorCheck
)

var (
	startSpanSignatureCols     = 2
	defaultStartSpanSignatures = []string{
		`\(go.opentelemetry.io/otel/trace.Tracer\).Start:opentelemetry`,
		`go.opencensus.io/trace.StartSpan:opencensus`,
		`go.opencensus.io/trace.StartSpanWithRemoteParent:opencensus`,
	}
)

func (c check) String() string {
	switch c {
	case endCheck:
		return "end"
	case setStatusCheck:
		return "set-status"
	case recordErrorCheck:
		return "record-error"
	default:
		return ""
	}
}

var checks = sync.OnceValue(func() map[string]check {
	return map[string]check{
		endCheck.String():         endCheck,
		setStatusCheck.String():   setStatusCheck,
		recordErrorCheck.String(): recordErrorCheck,
	}
})

type spanStartMatcher struct {
	signature *regexp.Regexp
	spanType  spanType
}

type checkConfig struct {
	warnings      io.Writer
	enabledChecks []string

	ignoreChecksSignaturesSlice []string

	startSpanMatchersSlice []string

	endCheckEnabled    bool
	setStatusEnabled   bool
	recordErrorEnabled bool

	ignoreChecksSignatures *regexp.Regexp

	startSpanMatchers            []spanStartMatcher
	startSpanMatchersCustomRegex *regexp.Regexp
}

func newDefaultConfig() *checkConfig {
	return &checkConfig{
		warnings:               os.Stderr,
		enabledChecks:          []string{endCheck.String()},
		startSpanMatchersSlice: defaultStartSpanSignatures,
	}
}

func (c *checkConfig) finalize() {
	c.parseSignatures()

	enabled := parseChecks(c.enabledChecks)
	c.endCheckEnabled = contains(enabled, endCheck)
	c.setStatusEnabled = contains(enabled, setStatusCheck)
	c.recordErrorEnabled = contains(enabled, recordErrorCheck)
}

func (c *checkConfig) parseSignatures() {
	c.parseIgnoreSignatures()
	c.parseStartSpanSignatures()
}

func (c *checkConfig) parseIgnoreSignatures() {
	if c.ignoreChecksSignatures == nil && len(c.ignoreChecksSignaturesSlice) > 0 {
		if len(c.ignoreChecksSignaturesSlice) == 1 && c.ignoreChecksSignaturesSlice[0] == "" {
			return
		}

		c.ignoreChecksSignatures = c.createRegex(c.ignoreChecksSignaturesSlice)
	}
}

func (c *checkConfig) parseStartSpanSignatures() {
	if c.startSpanMatchers != nil {
		return
	}

	customMatchers := []string{}
	for i, sig := range c.startSpanMatchersSlice {
		parts := strings.Split(sig, ":")

		if len(parts) != startSpanSignatureCols {
			fmt.Fprintf(c.warnings, "spancheck: invalid start span signature \"%s\". expected regex:telemetry-type\n", sig)

			continue
		}

		sig, sigType := parts[0], parts[1]
		if len(sig) < 1 {
			fmt.Fprintln(c.warnings, "spancheck: invalid start span signature, empty pattern")

			continue
		}

		spanType, ok := spanTypes()[sigType]
		if !ok {
			validSpanTypes := make([]string, 0, len(spanTypes()))
			for k := range spanTypes() {
				validSpanTypes = append(validSpanTypes, k)
			}

			fmt.Fprintf(c.warnings, "spancheck: invalid start span type \"%s\". expected one of %s\n", sigType, strings.Join(validSpanTypes, ", "))

			continue
		}

		regex, err := regexp.Compile(sig)
		if err != nil {
			fmt.Fprintf(c.warnings, "spancheck: failed to compile regex from signature %s: %v\n", sig, err)

			continue
		}

		c.startSpanMatchers = append(c.startSpanMatchers, spanStartMatcher{
			signature: regex,
			spanType:  spanType,
		})

		if i >= len(defaultStartSpanSignatures) {
			customMatchers = append(customMatchers, sig)
		}
	}

	c.startSpanMatchersCustomRegex = c.createRegex(customMatchers)
}

func parseChecks(checksSlice []string) []check {
	if len(checksSlice) == 0 {
		return nil
	}

	out := []check{}
	for _, name := range checksSlice {
		checkName := strings.TrimSpace(name)
		if checkName == "" {
			continue
		}

		c, ok := checks()[checkName]
		if !ok {
			continue
		}

		out = append(out, c)
	}

	return out
}

func (c *checkConfig) createRegex(sigs []string) *regexp.Regexp {
	if len(sigs) == 0 {
		return nil
	}

	regex := fmt.Sprintf("(%s)", strings.Join(sigs, "|"))
	regexCompiled, err := regexp.Compile(regex)
	if err != nil {
		fmt.Fprintf(c.warnings, "spancheck: failed to compile regex from signature flag regex=%s err=%v\n", regex, err)
		return nil
	}

	return regexCompiled
}

func contains(s []check, e check) bool {
	for _, a := range s {
		if a == e {
			return true
		}
	}

	return false
}
