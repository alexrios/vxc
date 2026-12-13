package modernize

import (
	"go/parser"
	"go/token"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/analyzerutil"
)

var docSections = sync.OnceValue(func() []string {
	f, err := parser.ParseFile(token.NewFileSet(), "", doc, parser.ParseComments|parser.PackageClauseOnly)
	if err != nil || f.Doc == nil {
		return nil
	}
	return strings.Split(f.Doc.Text(), "\n# ")
})

// docOf returns the summary of a sub-analyzer from the embedded doc, parsing the doc once for the whole suite.
func docOf(name string) string {
	for _, section := range docSections() {
		body := strings.TrimPrefix(section, "Analyzer "+name)
		if body == section || body == "" || (body[0] != '\r' && body[0] != '\n') {
			continue
		}
		if rest, ok := strings.CutPrefix(strings.TrimSpace(body), name+":"); ok {
			return strings.TrimSpace(rest)
		}
		break
	}
	return analyzerutil.MustExtractDoc(doc, name)
}
