// Package bidichk is the bidichk analyzer of github.com/breml/bidichk v0.3.4: it reports the bidirectional control
// runes of the disallowed-runes setting, or all nine when the setting names none.
package bidichk

import (
	"bytes"
	"fmt"
	"go/token"
	"os"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

type disallowed struct {
	name string
	r    rune
}

var all = []disallowed{
	{"LEFT-TO-RIGHT-EMBEDDING", '\u202a'},
	{"RIGHT-TO-LEFT-EMBEDDING", '\u202b'},
	{"POP-DIRECTIONAL-FORMATTING", '\u202c'},
	{"LEFT-TO-RIGHT-OVERRIDE", '\u202d'},
	{"RIGHT-TO-LEFT-OVERRIDE", '\u202e'},
	{"LEFT-TO-RIGHT-ISOLATE", '\u2066'},
	{"RIGHT-TO-LEFT-ISOLATE", '\u2067'},
	{"FIRST-STRONG-ISOLATE", '\u2068'},
	{"POP-DIRECTIONAL-ISOLATE", '\u2069'},
}

// Analyzer is bidichk with every disallowed rune.
var Analyzer = New(all)

// New returns the analyzer for the runes it disallows.
func New(runes []disallowed) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "bidichk",
		Doc:  "Checks for dangerous unicode character sequences",
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, runes)
		},
	}
}

// Configure builds the analyzer from a linters.settings.bidichk entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.BidichkSettings]("bidichk", m)
	if err != nil {
		return nil, err
	}
	on := map[string]bool{
		"LEFT-TO-RIGHT-EMBEDDING":    s.LeftToRightEmbedding,
		"RIGHT-TO-LEFT-EMBEDDING":    s.RightToLeftEmbedding,
		"POP-DIRECTIONAL-FORMATTING": s.PopDirectionalFormatting,
		"LEFT-TO-RIGHT-OVERRIDE":     s.LeftToRightOverride,
		"RIGHT-TO-LEFT-OVERRIDE":     s.RightToLeftOverride,
		"LEFT-TO-RIGHT-ISOLATE":      s.LeftToRightIsolate,
		"RIGHT-TO-LEFT-ISOLATE":      s.RightToLeftIsolate,
		"FIRST-STRONG-ISOLATE":       s.FirstStrongIsolate,
		"POP-DIRECTIONAL-ISOLATE":    s.PopDirectionalIsolate,
	}
	var runes []disallowed
	for _, d := range all {
		if on[d.name] {
			runes = append(runes, d)
		}
	}
	if len(runes) == 0 {
		runes = all
	}
	return New(runes), nil
}

func run(pass *analysis.Pass, runes []disallowed) (any, error) {
	readFile := pass.ReadFile
	if readFile == nil {
		readFile = os.ReadFile
	}
	for _, astFile := range pass.Files {
		f := pass.Fset.File(astFile.FileStart)
		if f == nil {
			continue
		}
		body, err := readFile(f.Name())
		if err != nil {
			return nil, err
		}
		for _, d := range runes {
			check(pass, body, f.Pos(0), d)
		}
	}
	return nil, nil
}

func check(pass *analysis.Pass, body []byte, pos token.Pos, d disallowed) {
	for start := 0; ; {
		idx := bytes.IndexRune(body[start:], d.r)
		if idx == -1 {
			return
		}
		start += idx
		pass.Report(analysis.Diagnostic{
			Pos:     pos + token.Pos(start),
			Message: fmt.Sprintf("found dangerous unicode character sequence %s", d.name),
		})
		start += utf8.RuneLen(d.r)
	}
}
