package tagalign_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/versatile-sh/vxc/lint/typed/native/tagalign"
)

func TestBlankTagIsSkipped(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), tagalign.Analyzer, "blank")
}
