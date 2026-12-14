package perfsprint

import (
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is perfsprint with golangci-lint's default settings.
var Analyzer = mustNew(typedapi.PerfsprintSettings{})

func mustNew(s typedapi.PerfsprintSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// New returns the analyzer for the settings, or the error of a flag they set that the analyzer rejects.
func New(s typedapi.PerfsprintSettings) (*analysis.Analyzer, error) {
	a := newAnalyzer()
	for name, on := range map[string]bool{
		"integer-format": or(s.IntegerFormat, true),
		"int-conversion": or(s.IntConversion, true),
		"error-format":   or(s.ErrorFormat, true),
		"err-error":      s.ErrError,
		"errorf":         or(s.Errorf, true),
		"string-format":  or(s.StringFormat, true),
		"sprintf1":       or(s.Sprintf1, true),
		"strconcat":      or(s.Strconcat, true),
		"bool-format":    or(s.BoolFormat, true),
		"hex-format":     or(s.HexFormat, true),
		"concat-loop":    or(s.ConcatLoop, true),
		"loop-other-ops": s.LoopOtherOps,
		"fiximports":     false,
	} {
		if err := a.Flags.Set(name, strconv.FormatBool(on)); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Configure builds the analyzer from a linters.settings.perfsprint entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.PerfsprintSettings]("perfsprint", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

func or(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}
