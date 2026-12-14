package tagalign

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/structtag"
	"golang.org/x/tools/go/analysis"
)

// Style is the style.
type Style int

const (
	// DefaultStyle is the default style.
	DefaultStyle Style = iota
	// StrictStyle is the strict style.
	StrictStyle
)

const (
	errTagValueSyntax = "bad syntax for struct tag value"
)

// NewAnalyzer is the new analyzer.
func NewAnalyzer(options ...Option) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "tagalign",
		Doc:  "check that struct tags are well aligned",
		Run: func(p *analysis.Pass) (any, error) {
			Run(p, options...)
			return nil, nil
		},
	}
}

// Run is the run.
func Run(pass *analysis.Pass, options ...Option) {
	for _, f := range pass.Files {
		filename := getFilename(pass.Fset, f)
		if !strings.HasSuffix(filename, ".go") {
			continue
		}

		h := &Helper{
			style: DefaultStyle,
			align: true,
		}
		for _, opt := range options {
			opt(h)
		}

		if h.style == StrictStyle && (!h.align || !h.sort) {
			h.style = DefaultStyle
		}

		if !h.align && !h.sort {
			return
		}

		ast.Inspect(f, func(n ast.Node) bool {
			h.findNested(pass, n)
			return true
		})

		h.Process(pass)
	}
}

// Helper is the helper.
type Helper struct {
	style Style

	align         bool
	sort          bool
	fixedTagOrder []string

	singleFields            []*ast.Field
	consecutiveFieldsGroups [][]*ast.Field
}

func (w *Helper) find(pass *analysis.Pass, n ast.Node) {
	v, ok := n.(*ast.StructType)
	if !ok {
		return
	}

	fields := v.Fields.List
	if len(fields) == 0 {
		return
	}

	fs := make([]*ast.Field, 0)
	split := func() {
		n := len(fs)
		if n > 1 {
			w.consecutiveFieldsGroups = append(w.consecutiveFieldsGroups, fs)
		} else if n == 1 {
			w.singleFields = append(w.singleFields, fs[0])
		}

		fs = nil
	}

	for i, field := range fields {
		if field.Tag == nil {
			split()
			continue
		}

		if i > 0 {
			if fields[i-1].Tag == nil {
				fs = append(fs, field)
				continue
			}
			preLineNum := pass.Fset.Position(fields[i-1].Tag.Pos()).Line
			lineNum := pass.Fset.Position(field.Tag.Pos()).Line
			if lineNum-preLineNum > 1 {
				split()
			}
		}

		fs = append(fs, field)
	}

	split()
}

func (w *Helper) findNested(pass *analysis.Pass, n ast.Node) {
	if v, ok := n.(*ast.StructType); ok {
		w.find(pass, v)
	}
}

func (w *Helper) report(pass *analysis.Pass, field *ast.Field, msg, replaceStr string) {
	pass.Report(analysis.Diagnostic{
		Pos:     field.Tag.Pos(),
		End:     field.Tag.End(),
		Message: msg,
		SuggestedFixes: []analysis.SuggestedFix{
			{
				Message: msg,
				TextEdits: []analysis.TextEdit{
					{
						Pos:     field.Tag.Pos(),
						End:     field.Tag.End(),
						NewText: []byte(replaceStr),
					},
				},
			},
		},
	})
}

// Process is the process.
func (w *Helper) Process(pass *analysis.Pass) {
	for _, fields := range w.consecutiveFieldsGroups {
		offsets := make([]int, len(fields))

		var maxTagNum int
		var tagsGroup, notSortedTagsGroup [][]*structtag.Tag

		var uniqueKeys []string
		addKey := func(k string) {
			for _, key := range uniqueKeys {
				if key == k {
					return
				}
			}
			uniqueKeys = append(uniqueKeys, k)
		}

		kept := make([]*ast.Field, 0, len(fields))
		for _, field := range fields {
			column := pass.Fset.Position(field.Tag.Pos()).Column - 1
			offsets[len(kept)] = column

			tag, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				w.report(pass, field, errTagValueSyntax, field.Tag.Value)
				continue
			}

			tags, err := structtag.Parse(tag)
			if errors.Is(err, structtag.ErrNoTags) {
				continue
			}
			if err != nil {
				w.report(pass, field, err.Error(), field.Tag.Value)
				continue
			}

			maxTagNum = max(maxTagNum, tags.Len())

			if w.sort {
				cp := make([]*structtag.Tag, tags.Len())
				for i, tag := range tags.Tags() {
					cp[i] = tag
				}
				notSortedTagsGroup = append(notSortedTagsGroup, cp)
				sortTags(w.fixedTagOrder, tags)
			}
			for _, t := range tags.Tags() {
				addKey(t.Key)
			}
			tagsGroup = append(tagsGroup, tags.Tags())

			kept = append(kept, field)
		}
		fields = kept

		if w.sort && StrictStyle == w.style {
			sortKeys(w.fixedTagOrder, uniqueKeys)
			maxTagNum = len(uniqueKeys)
		}

		type tagLen struct {
			Key string
			Len int
		}
		tagMaxLens := make([]tagLen, maxTagNum)
		for j := 0; j < maxTagNum; j++ {
			var maxLength int
			var key string
			for i := 0; i < len(tagsGroup); i++ {
				if w.style == StrictStyle {
					key = uniqueKeys[j]

					for _, tag := range tagsGroup[i] {
						if tag.Key == key {
							maxLength = max(maxLength, len(tag.String()))
							break
						}
					}
				} else {
					if len(tagsGroup[i]) <= j {
						continue
					}
					maxLength = max(maxLength, len(tagsGroup[i][j].String()))
				}
			}
			tagMaxLens[j] = tagLen{key, maxLength}
		}

		for i, field := range fields {
			tags := tagsGroup[i]

			var newTagStr string
			if w.align {
				newTagBuilder := strings.Builder{}
				for i, n := 0, 0; i < len(tags) && n < len(tagMaxLens); {
					tag := tags[i]
					var format string
					if w.style == StrictStyle {
						if tagMaxLens[n].Key == tag.Key {
							format = alignFormat(tagMaxLens[n].Len + 1)
							fmt.Fprintf(&newTagBuilder, format, tag.String())
							i++
							n++
						} else {
							format = alignFormat(tagMaxLens[n].Len + 1)
							fmt.Fprintf(&newTagBuilder, format, "")
							n++
						}
					} else {
						format = alignFormat(tagMaxLens[n].Len + 1)
						fmt.Fprintf(&newTagBuilder, format, tag.String())
						i++
						n++
					}
				}
				newTagStr = newTagBuilder.String()
			} else {
				if w.sort && reflect.DeepEqual(notSortedTagsGroup[i], tags) {
					continue
				}
				tagsStr := make([]string, len(tags))
				for i, tag := range tags {
					tagsStr[i] = tag.String()
				}
				newTagStr = strings.Join(tagsStr, " ")
			}

			unquoteTag := strings.TrimRight(newTagStr, " ")

			newTagValue := fmt.Sprintf("`%s`", unquoteTag)
			if field.Tag.Value == newTagValue {
				continue
			}

			msg := "tag is not aligned, should be: " + unquoteTag

			w.report(pass, field, msg, newTagValue)
		}
	}

	for _, field := range w.singleFields {
		tag, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			w.report(pass, field, errTagValueSyntax, field.Tag.Value)
			continue
		}

		tags, err := structtag.Parse(tag)
		if errors.Is(err, structtag.ErrNoTags) {
			continue
		}
		if err != nil {
			w.report(pass, field, err.Error(), field.Tag.Value)
			continue
		}
		originalTags := append([]*structtag.Tag(nil), tags.Tags()...)
		if w.sort {
			sortTags(w.fixedTagOrder, tags)
		}

		newTagValue := fmt.Sprintf("`%s`", tags.String())
		if reflect.DeepEqual(originalTags, tags.Tags()) && field.Tag.Value == newTagValue {
			continue
		}

		msg := "tag is not aligned , should be: " + tags.String()

		w.report(pass, field, msg, newTagValue)
	}
}

func sortTags(fixedOrder []string, tags *structtag.Tags) {
	slices.SortFunc(tags.Tags(), func(a, b *structtag.Tag) int {
		return compareByFixedOrder(fixedOrder)(a.Key, b.Key)
	})
}

func sortKeys(fixedOrder []string, keys []string) {
	slices.SortFunc(keys, compareByFixedOrder(fixedOrder))
}

func compareByFixedOrder(fixedOrder []string) func(a, b string) int {
	return func(a, b string) int {
		oi := slices.Index(fixedOrder, a)
		oj := slices.Index(fixedOrder, b)

		if oi == -1 && oj == -1 {
			return strings.Compare(a, b)
		}

		if oi == -1 {
			return 1
		}

		if oj == -1 {
			return -1
		}

		return cmp.Compare(oi, oj)
	}
}

func alignFormat(length int) string {
	return "%" + fmt.Sprintf("-%ds", length)
}

func getFilename(fset *token.FileSet, file *ast.File) string {
	filename := fset.PositionFor(file.Pos(), true).Filename
	if !strings.HasSuffix(filename, ".go") {
		return fset.PositionFor(file.Pos(), false).Filename
	}

	return filename
}
