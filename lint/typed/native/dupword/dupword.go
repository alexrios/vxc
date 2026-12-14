// Package dupword is the dupword analyzer of github.com/Abirdcfly/dupword v0.1.8: a word repeated in a comment or a
// string is reported with a fix that keeps one copy.
package dupword

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const (
	message       = "Duplicate words (%s) found"
	commentPrefix = `//`
)

// Options are the settings of the analyzer, as golangci-lint reads them.
type Options struct {
	Keywords       []string
	Ignore         []string
	CommentsOnly   bool
	SkipRawStrings bool
}

// Analyzer is dupword with its default options.
var Analyzer = New(Options{})

// New returns the analyzer for the options.
func New(o Options) *analysis.Analyzer {
	a := &analyzer{
		keywords:       listOf(o.Keywords),
		ignoreWords:    map[string]bool{},
		commentsOnly:   o.CommentsOnly,
		skipRawStrings: o.SkipRawStrings,
	}
	for _, w := range listOf(o.Ignore) {
		a.ignoreWords[w] = true
	}
	return &analysis.Analyzer{
		Name:             "dupword",
		Doc:              "checks for duplicate words in the source code (usually miswritten)\n\nThis analyzer checks miswritten duplicate words in comments or package doc or string declaration",
		Requires:         []*analysis.Analyzer{inspect.Analyzer},
		Run:              a.run,
		RunDespiteErrors: true,
	}
}

// Configure builds the analyzer from a linters.settings.dupword entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.DupwordSettings]("dupword", m)
	if err != nil {
		return nil, err
	}
	return New(Options{Keywords: s.Keywords, Ignore: s.Ignore, CommentsOnly: s.CommentsOnly, SkipRawStrings: s.SkipRawStrings}), nil
}

func listOf(items []string) []string {
	joined := strings.Join(items, ",")
	if joined == "" {
		return nil
	}
	return strings.Split(joined, ",")
}

type analyzer struct {
	keywords       []string
	ignoreWords    map[string]bool
	commentsOnly   bool
	skipRawStrings bool
}

func (a *analyzer) run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		a.fixDuplicateWordInComment(pass, file)
	}
	if a.commentsOnly {
		return nil, nil
	}
	pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Preorder([]ast.Node{(*ast.BasicLit)(nil)}, func(n ast.Node) {
		if lit, ok := n.(*ast.BasicLit); ok {
			a.fixDuplicateWordInString(pass, lit)
		}
	})
	return nil, nil
}

func (a *analyzer) fixDuplicateWordInComment(pass *analysis.Pass, f *ast.File) {
	isTestFile := strings.HasSuffix(pass.Fset.File(f.FileStart).Name(), "_test.go")
	for _, cg := range f.Comments {
		if isTestFile && isExampleOutputStart(cg.List[0].Text) {
			continue
		}
		var preLine *ast.Comment
		for _, c := range cg.List {
			update, keyword, find := a.check(c.Text)
			if find {
				pass.Report(analysis.Diagnostic{Pos: c.Slash, End: c.End(), Message: fmt.Sprintf(message, keyword), SuggestedFixes: []analysis.SuggestedFix{{
					Message: "Update",
					TextEdits: []analysis.TextEdit{{
						Pos:     c.Slash,
						End:     c.End(),
						NewText: []byte(update),
					}},
				}}})
			}
			if preLine != nil {
				fields := strings.Fields(preLine.Text)
				if len(fields) < 1 {
					continue
				}
				preLineContent := fields[len(fields)-1] + "\n"
				thisLineContent := c.Text
				if find {
					thisLineContent = update
				}
				before, after, _ := strings.Cut(thisLineContent, commentPrefix)
				update, keyword, find := a.check(preLineContent + after)
				if find {
					var suggestedFixes []analysis.SuggestedFix
					if strings.Contains(update, preLineContent) {
						update = before + commentPrefix + strings.TrimPrefix(update, preLineContent)
						suggestedFixes = []analysis.SuggestedFix{{
							Message: "Update",
							TextEdits: []analysis.TextEdit{{
								Pos:     c.Slash,
								End:     c.End(),
								NewText: []byte(update),
							}},
						}}
					}
					pass.Report(analysis.Diagnostic{Pos: c.Slash, End: c.End(), Message: fmt.Sprintf(message, keyword), SuggestedFixes: suggestedFixes})
				}
			}
			preLine = c
		}
	}
}

func (a *analyzer) fixDuplicateWordInString(pass *analysis.Pass, lit *ast.BasicLit) {
	if lit.Kind != token.STRING {
		return
	}
	if a.skipRawStrings && len(lit.Value) > 0 && lit.Value[0] == '`' {
		return
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		value = lit.Value
	}
	quote := value != lit.Value
	isRawString := quote && len(lit.Value) > 0 && lit.Value[0] == '`'
	update, keyword, find := a.check(value)
	if quote {
		if isRawString {
			update = "`" + update + "`"
		} else {
			update = strconv.Quote(update)
		}
	}
	if find {
		pass.Report(analysis.Diagnostic{Pos: lit.Pos(), End: lit.End(), Message: fmt.Sprintf(message, keyword), SuggestedFixes: []analysis.SuggestedFix{{
			Message: "Update",
			TextEdits: []analysis.TextEdit{{
				Pos:     lit.Pos(),
				End:     lit.End(),
				NewText: []byte(update),
			}},
		}}})
	}
}

func (a *analyzer) checkOneKey(raw, key string) (string, string, bool) {
	var find bool
	var newText, findWord string
	if key == "" {
		has := false
		fields := strings.Fields(raw)
		for i := range fields {
			if i == len(fields)-1 {
				break
			}
			if fields[i] == fields[i+1] {
				has = true
			}
		}
		if !has {
			return "", "", false
		}
	} else if x := strings.Split(raw, key); len(x) < 2 {
		return "", "", false
	}

	findWordMap := make(map[string]bool, 4)
	newLine := strings.Builder{}
	wordStart, spaceStart := 0, 0
	curWord, preWord := "", ""
	lastSpace := ""
	var lastRune int32
	for i, r := range raw {
		if !unicode.IsSpace(r) && unicode.IsSpace(lastRune) {
			symbol := raw[spaceStart:i]
			if ((key != "" && curWord == key) || key == "") && curWord == preWord && curWord != "" {
				if !a.excludeWords(cutTrailingCommas(curWord)) {
					find = true
					findWordMap[curWord] = true
					newLine.WriteString(lastSpace)
					symbol = ""
				}
			} else {
				newLine.WriteString(lastSpace)
				newLine.WriteString(curWord)
			}
			lastSpace = symbol
			preWord = curWord
			wordStart = i
		} else if unicode.IsSpace(r) && !unicode.IsSpace(lastRune) {
			spaceStart = i
			curWord = raw[wordStart:i]
		} else if i == len(raw)-1 && !unicode.IsSpace(r) {
			word := raw[wordStart:]
			if ((key != "" && word == key) || key == "") && word == preWord {
				if !a.excludeWords(cutTrailingCommas(word)) {
					find = true
					findWordMap[word] = true
				}
			} else {
				newLine.WriteString(lastSpace)
				newLine.WriteString(word)
			}
		}
		lastRune = r
	}
	if len(raw) > 0 && unicode.IsSpace(rune(raw[len(raw)-1])) {
		if curWord != "" {
			if ((key != "" && curWord == key) || key == "") && curWord == preWord && curWord != "" {
				if !a.excludeWords(cutTrailingCommas(curWord)) {
					find = true
					findWordMap[curWord] = true
				} else {
					newLine.WriteString(lastSpace)
					newLine.WriteString(curWord)
				}
			} else {
				newLine.WriteString(lastSpace)
				newLine.WriteString(curWord)
			}
		}
		newLine.WriteString(raw[spaceStart:])
	}
	if find {
		newText = newLine.String()
		words := make([]string, 0, len(findWordMap))
		for k := range findWordMap {
			words = append(words, k)
		}
		sort.Strings(words)
		findWord = strings.Join(words, ",")
	}
	return newText, findWord, find
}

func (a *analyzer) check(raw string) (string, string, bool) {
	var update, keyword string
	var find bool
	for _, key := range a.keywords {
		updateOne, _, findOne := a.checkOneKey(raw, key)
		if findOne {
			raw = updateOne
			find = findOne
			update = updateOne
			if keyword == "" {
				keyword = key
			} else {
				keyword = keyword + "," + key
			}
		}
	}
	if len(a.keywords) == 0 {
		return a.checkOneKey(raw, "")
	}
	return update, keyword, find
}

func (a *analyzer) excludeWords(word string) bool {
	firstRune, _ := utf8.DecodeRuneInString(word)
	if unicode.IsDigit(firstRune) || unicode.IsPunct(firstRune) || unicode.IsSymbol(firstRune) {
		return true
	}
	return a.ignoreWords[word]
}

func isExampleOutputStart(comment string) bool {
	return strings.HasPrefix(comment, "// Output:") ||
		strings.HasPrefix(comment, "// output:") ||
		strings.HasPrefix(comment, "// Unordered output:") ||
		strings.HasPrefix(comment, "// unordered output:")
}

func cutTrailingCommas(s string) string {
	result, _ := strings.CutSuffix(s, ",")
	return result
}
