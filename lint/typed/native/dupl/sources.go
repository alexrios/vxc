package dupl

import (
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
)

func relativeTo(workdir, name string) string {
	wd := workdir
	if wd == "" {
		var err error
		if wd, err = os.Getwd(); err != nil {
			return name
		}
	}
	if rel, err := filepath.Rel(wd, name); err == nil {
		return rel
	}
	return name
}

type source struct {
	file  *token.File
	lines map[int]token.Pos
}

func (s *source) Pos(line, col int) token.Pos {
	var pos token.Pos
	if s.lines != nil {
		p, ok := s.lines[line]
		if !ok {
			return token.NoPos
		}
		pos = p
	} else {
		if line < 1 || line > s.file.LineCount() {
			return token.NoPos
		}
		pos = s.file.LineStart(line)
	}
	if col > 1 {
		pos += token.Pos(col - 1)
	}
	return pos
}

func sources(pass *analysis.Pass) map[string]*source {
	out := map[string]*source{}
	for _, f := range pass.Files {
		tf := pass.Fset.File(f.Pos())
		if tf.LineCount() == 0 {
			continue
		}
		if !redirected(tf) {
			if !generatedByCgo(tf.Name()) {
				out[tf.Name()] = &source{file: tf}
			}
			continue
		}
		for i := 1; i <= tf.LineCount(); i++ {
			p := tf.PositionFor(tf.LineStart(i), true)
			if p.Filename == tf.Name() || !strings.HasSuffix(p.Filename, ".go") || generatedByCgo(p.Filename) {
				continue
			}
			s := out[p.Filename]
			if s == nil {
				s = &source{file: tf, lines: map[int]token.Pos{}}
				out[p.Filename] = s
			}
			if s.lines == nil {
				continue
			}
			if _, seen := s.lines[p.Line]; !seen {
				s.lines[p.Line] = tf.LineStart(i)
			}
		}
	}
	return out
}

func redirected(tf *token.File) bool {
	for _, line := range []int{min(2, tf.LineCount()), tf.LineCount()} {
		if tf.PositionFor(tf.LineStart(line), true).Filename != tf.Name() {
			return true
		}
	}
	return false
}

func generatedByCgo(name string) bool { return strings.HasPrefix(filepath.Base(name), "_cgo_") }
