package nilnil

import (
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is nilnil with golangci-lint's default settings.
var Analyzer = mustNew(typedapi.NilnilSettings{})

func mustNew(s typedapi.NilnilSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// New returns the analyzer for the settings, or the error of a flag they set that the analyzer rejects.
func New(s typedapi.NilnilSettings) (*analysis.Analyzer, error) {
	a := newAnalyzer()
	for name, v := range map[string]string{
		"only-two":        strconv.FormatBool(or(s.OnlyTwo, true)),
		"detect-opposite": strconv.FormatBool(s.DetectOpposite),
		"checked-types":   strings.Join(s.CheckedTypes, ","),
	} {
		if err := a.Flags.Set(name, v); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Configure builds the analyzer from a linters.settings.nilnil entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.NilnilSettings]("nilnil", m)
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
