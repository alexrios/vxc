// Package misspell is vxc's own port of golangci-lint's misspell linter, with the same findings as the hosted one.
// A byte scan flags the lines the upstream check can report on, and only those run the upstream replacer.
package misspell

import (
	"fmt"
	"go/token"
	"os"
	"reflect"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/internal/misspellcfg"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer is misspell with golangci-lint's default settings.
var Analyzer = mustNew(typedapi.MisspellSettings{})

func mustNew(s typedapi.MisspellSettings) *analysis.Analyzer {
	a, err := New(s)
	if err != nil {
		panic(err)
	}
	return a
}

// New returns the analyzer for the settings, or the error golangci-lint gives for them.
func New(s typedapi.MisspellSettings) (*analysis.Analyzer, error) {
	region, extra, err := misspellcfg.Normalize(s)
	if err != nil {
		return nil, err
	}
	restricted, ignore := strings.EqualFold(s.Mode, "restricted"), s.IgnoreRules
	compiled := sync.OnceValue(func() *rules {
		list := pairs(mainWords)
		switch region {
		case misspellcfg.American:
			list = append(list, pairs(americanWords)...)
		case misspellcfg.British:
			list = append(list, pairs(britishWords)...)
		}
		list = append(list, extra...)
		if len(ignore) > 0 {
			list = removeRules(list, ignore)
		}
		return compile(list)
	})
	return &analysis.Analyzer{
		Name:       "misspell",
		Doc:        "reports commonly misspelled English words, with golangci-lint's misspell settings and wording",
		ResultType: reflect.TypeFor[struct{}](),
		Run: func(pass *analysis.Pass) (any, error) {
			r := compiled()
			readFile := pass.ReadFile
			if readFile == nil {
				readFile = os.ReadFile
			}
			for _, f := range pass.Files {
				tf := pass.Fset.File(f.FileStart)
				if tf == nil {
					continue
				}
				src, err := readFile(tf.Name())
				if err != nil {
					return nil, err
				}
				var diffs []diff
				if restricted {
					diffs = r.restricted(src)
				} else {
					diffs = r.all(src)
				}
				fileEnd := token.Pos(tf.Base() + tf.Size())
				for _, d := range diffs {
					if d.line < 1 || d.line > tf.LineCount() {
						continue
					}
					pos := tf.LineStart(d.line) + token.Pos(d.column)
					end := pos + token.Pos(len(d.original))
					diag := analysis.Diagnostic{
						Pos:     pos,
						End:     end,
						Message: fmt.Sprintf("%#q is a misspelling of %#q", d.original, d.corrected),
					}
					if d.column >= 0 && end <= fileEnd {
						if off := tf.Offset(pos); off >= 0 && off+len(d.original) <= len(src) && string(src[off:off+len(d.original)]) == d.original {
							diag.SuggestedFixes = []analysis.SuggestedFix{{
								Message: fmt.Sprintf("replace %#q with %#q", d.original, d.corrected),
								TextEdits: []analysis.TextEdit{{
									Pos:     pos,
									End:     end,
									NewText: []byte(d.corrected),
								}},
							}}
						}
					}
					pass.Report(diag)
				}
			}
			return struct{}{}, nil
		},
	}, nil
}

// Configure builds the analyzer from a linters.settings.misspell entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.MisspellSettings]("misspell", m)
	if err != nil {
		return nil, err
	}
	return New(s)
}

func (r *rules) all(src []byte) []diff {
	var out []diff
	r.gate.flagged(src, func(start, end, line int) { r.line(string(src[start:end]), line, &out) })
	return out
}

func (r *rules) restricted(src []byte) []diff {
	found := false
	r.gate.flagged(src, func(int, int, int) { found = true })
	if !found {
		return nil
	}
	return r.goSource(string(src))
}
