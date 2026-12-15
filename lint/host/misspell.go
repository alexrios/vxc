package host

import (
	"fmt"
	"go/token"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/golangci/misspell"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/internal/misspellcfg"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func misspellLinter(s typedapi.MisspellSettings) (*analysis.Analyzer, error) {
	region, extra, err := misspellcfg.Normalize(s)
	if err != nil {
		return nil, err
	}

	ignore := slices.Clone(s.IgnoreRules)
	restricted := strings.EqualFold(s.Mode, "restricted")

	buildReplacer := sync.OnceValue(func() *misspell.Replacer {
		r := misspell.New()
		switch region {
		case misspellcfg.American:
			r.AddRuleList(misspell.DictAmerican)
		case misspellcfg.British:
			r.AddRuleList(misspell.DictBritish)
		}
		if len(extra) > 0 {
			r.AddRuleList(extra)
		}
		if len(ignore) > 0 {
			r.RemoveRule(ignore)
		}
		r.Compile()
		return r
	})

	return &analysis.Analyzer{
		Name: "misspell",
		Doc:  "Checks for commonly misspelled English words in Go source files.",
		Run: func(pass *analysis.Pass) (any, error) {
			r := buildReplacer()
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
				var diffs []misspell.Diff
				if restricted {
					_, diffs = r.ReplaceGo(string(src))
				} else {
					_, diffs = r.Replace(string(src))
				}
				fileEnd := token.Pos(tf.Base() + tf.Size())
				for _, d := range diffs {
					if d.Line < 1 || d.Line > tf.LineCount() {
						continue
					}
					start := tf.LineStart(d.Line) + token.Pos(d.Column)
					end := start + token.Pos(len(d.Original))
					diag := analysis.Diagnostic{
						Pos:     start,
						End:     end,
						Message: fmt.Sprintf("%#q is a misspelling of %#q", d.Original, d.Corrected),
					}
					if d.Column >= 0 && end <= fileEnd {
						if off := tf.Offset(start); off >= 0 && off+len(d.Original) <= len(src) && string(src[off:off+len(d.Original)]) == d.Original {
							diag.SuggestedFixes = []analysis.SuggestedFix{{
								Message: fmt.Sprintf("replace %#q with %#q", d.Original, d.Corrected),
								TextEdits: []analysis.TextEdit{{
									Pos:     start,
									End:     end,
									NewText: []byte(d.Corrected),
								}},
							}}
						}
					}
					pass.Report(diag)
				}
			}
			return nil, nil
		},
	}, nil
}
