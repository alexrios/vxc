package modernize

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/analysis/analyzerutil"
)

func TestTheSharedDocParseGivesWhatEachAnalyzerExtractsItself(t *testing.T) {
	for _, a := range Suite {
		want, err := analyzerutil.ExtractDoc(doc, a.Name)
		if err != nil {
			t.Fatalf("%s: %v", a.Name, err)
		}
		if got := docOf(a.Name); got != want || a.Doc != want {
			t.Errorf("%s: docOf = %q, Doc = %q, want %q", a.Name, got, a.Doc, want)
		}
	}
}
