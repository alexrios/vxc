package predeclared

import (
	"fmt"
	"io"
	"maps"
	"os"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Default is predeclared with golangci-lint's default settings.
var Default = predeclaredLinter(typedapi.PredeclaredSettings{})

// Configure builds the analyzer from a linters.settings.predeclared entry, as the hosted one reads it.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.PredeclaredSettings]("predeclared", m)
	if err != nil {
		return nil, err
	}
	return predeclaredLinter(s), nil
}

type globalFlags struct {
	upstream *analysis.Analyzer
	mu       sync.RWMutex
	applied  map[string]string
}

func (g *globalFlags) with(values map[string]string) *analysis.Analyzer {
	a := *g.upstream
	a.Run = func(pass *analysis.Pass) (any, error) {
		for {
			g.mu.RLock()
			if g.applied != nil && maps.Equal(g.applied, values) {
				defer g.mu.RUnlock()
				return g.upstream.Run(pass)
			}
			g.mu.RUnlock()
			g.mu.Lock()
			for k, v := range values {
				if err := g.upstream.Flags.Set(k, v); err != nil {
					g.applied = nil
					g.mu.Unlock()
					return nil, err
				}
			}
			g.applied = values
			g.mu.Unlock()
		}
	}
	return &a
}

var warnings io.Writer = os.Stderr

var predeclaredFlags = &globalFlags{upstream: Analyzer}

func predeclaredMode(modes []string) string {
	var b strings.Builder
	for _, m := range modes {
		switch m {
		case "declare":
			b.WriteByte('d')
		case "shadow":
			b.WriteByte('s')
		default:
			fmt.Fprintf(warnings, "predeclared: unsupported mode %q\n", m)
			b.WriteByte('s')
		}
	}
	if b.Len() == 0 {
		return "s"
	}
	return b.String()
}

func predeclaredLinter(s typedapi.PredeclaredSettings) *analysis.Analyzer {
	return predeclaredFlags.with(map[string]string{
		"ignore":   strings.Join(s.Ignore, ","),
		"q":        strconv.FormatBool(s.QualifiedName),
		"mode":     predeclaredMode(s.Mode),
		"pkglevel": "false",
	})
}
