// Package dupl is the dupl linter of github.com/golangci/dupl, owned by vxc: fragments of Go code that repeat over a
// threshold of syntax nodes, found with a suffix tree over the serialized syntax of each file.
package dupl

import (
	"fmt"
	"go/ast"
	"go/token"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sort"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const defaultThreshold = 150

// Analyzer is the dupl analyzer with the default threshold.
var Analyzer = New(typedapi.DuplSettings{}, "")

// New returns the analyzer for the given settings, naming the other copy of a duplicate relative to workdir (the process
// working directory when empty); a threshold that is not set keeps its default of 150 nodes.
func New(s typedapi.DuplSettings, workdir string) *analysis.Analyzer {
	threshold := defaultThreshold
	if s.Threshold != nil {
		threshold = *s.Threshold
	}
	return &analysis.Analyzer{
		Name: "dupl",
		Doc:  "Detects duplicate fragments of code.",
		Run: func(pass *analysis.Pass) (any, error) {
			files := sources(pass)
			names := slices.Sorted(maps.Keys(files))
			issues, err := clones(names, fileASTs(pass.Fset, pass.Files), pass.Fset, threshold)
			if err != nil {
				return nil, err
			}
			for _, i := range issues {
				src, ok := files[i.from.filename]
				if !ok {
					continue
				}
				p := src.Pos(i.from.lineStart, 1)
				if !p.IsValid() {
					continue
				}
				pass.Report(analysis.Diagnostic{
					Pos:      p,
					Category: typedapi.LinesCategory(i.from.lineEnd, true),
					Message: fmt.Sprintf("%d-%d lines are duplicate of `%s:%d-%d`", i.from.lineStart, i.from.lineEnd,
						relativeTo(workdir, i.to.filename), i.to.lineStart, i.to.lineEnd),
				})
			}
			return nil, nil
		},
	}
}

// Configure builds the analyzer from the settings of the linter's entry in the configuration file, for a run in the
// process working directory.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	return ConfigureAt(m, "")
}

// ConfigureAt builds the analyzer from the linter's settings entry, naming the other copy of a duplicate relative to
// workdir; empty means the process working directory.
func ConfigureAt(m map[string]any, workdir string) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.DuplSettings]("dupl", m)
	if err != nil {
		return nil, err
	}
	return New(s, workdir), nil
}

type clone struct {
	filename  string
	lineStart int
	lineEnd   int
}

type issue struct {
	from, to clone
}

func clones(files []string, parsed map[string]*ast.File, fset *token.FileSet, threshold int) ([]issue, error) {
	var data []*node
	tree := newSTree()
	for _, f := range files {
		var root *node
		if file := parsed[f]; file != nil {
			root = transformAST(fset, f, file)
		} else {
			parsedRoot, err := parseFile(f)
			if err != nil {
				slog.Error("dupl: skipping a file that does not parse", "file", f, "err", err)
				continue
			}
			root = parsedRoot
		}
		seq := serialize(root)
		data = append(data, seq...)
		for _, n := range seq {
			tree.update(n)
		}
	}
	tree.update(&node{Typ: -1})

	groups := make(map[string][][]*node)
	for _, m := range tree.findDuplOver(threshold) {
		sm := findSyntaxUnits(data, m, threshold)
		if len(sm.frags) > 0 {
			groups[sm.hash] = append(groups[sm.hash], sm.frags...)
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []issue
	for _, k := range keys {
		uniq := unique(groups[k])
		if len(uniq) > 1 {
			issues, err := makeIssues(uniq)
			if err != nil {
				return nil, err
			}
			out = append(out, issues...)
		}
	}
	return out, nil
}

func unique(group [][]*node) [][]*node {
	seen := make(map[string]map[int]struct{})
	var out [][]*node
	for _, seq := range group {
		n := seq[0]
		file, ok := seen[n.Filename]
		if !ok {
			file = make(map[int]struct{})
			seen[n.Filename] = file
		}
		if _, ok := file[n.Pos]; !ok {
			file[n.Pos] = struct{}{}
			out = append(out, seq)
		}
	}
	return out
}

func makeIssues(dups [][]*node) ([]issue, error) {
	cl, err := cloneInfo(dups)
	if err != nil {
		return nil, err
	}
	sort.Sort(byNameAndLine(cl))
	out := make([]issue, 0, len(cl))
	for i, c := range cl {
		out = append(out, issue{from: c, to: cl[(i+1)%len(cl)]})
	}
	return out, nil
}

func cloneInfo(dups [][]*node) ([]clone, error) {
	out := make([]clone, len(dups))
	cache := make(map[string][]byte)
	for i, dup := range dups {
		first, last := dup[0], dup[len(dup)-1]
		src, ok := cache[first.Filename]
		if !ok {
			b, err := os.ReadFile(first.Filename)
			if err != nil {
				return nil, err
			}
			src = b
			cache[first.Filename] = src
		}
		start, end := blockLines(src, first.Pos, last.End)
		out[i] = clone{filename: first.Filename, lineStart: start, lineEnd: end}
	}
	return out, nil
}

func blockLines(file []byte, from, to int) (int, int) {
	line := 1
	lineStart, lineEnd := 0, 0
	for offset, b := range file {
		if b == '\n' {
			line++
		}
		if offset == from {
			lineStart = line
		}
		if offset == to-1 {
			lineEnd = line
			break
		}
	}
	return lineStart, lineEnd
}

type byNameAndLine []clone

func (c byNameAndLine) Len() int { return len(c) }

func (c byNameAndLine) Swap(i, j int) { c[i], c[j] = c[j], c[i] }

func (c byNameAndLine) Less(i, j int) bool {
	if c[i].filename == c[j].filename {
		return c[i].lineStart < c[j].lineStart
	}
	return c[i].filename < c[j].filename
}
