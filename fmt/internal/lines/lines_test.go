//go:build parity

package lines_test

import (
	"bytes"
	"encoding/json"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/internal/lines"
)

func TestGolinesGoldens(t *testing.T) {
	gomodcache := os.Getenv("GOMODCACHE")
	if gomodcache == "" {
		gomodcache = filepath.Join(build.Default.GOPATH, "pkg", "mod")
	}
	inputs, _ := filepath.Glob(filepath.Join(gomodcache, "github.com", "golangci", "golines@v0.16.0", "shorten", "testdata", "*", "*.go"))
	if len(inputs) == 0 {
		t.Fatal("golines v0.16.0 is not in the module cache: go mod download github.com/golangci/golines@v0.16.0")
	}
	same, ran := 0, 0
	for _, in := range inputs {
		cfg := lines.Default()
		if data, err := os.ReadFile(strings.TrimSuffix(in, ".go") + ".json"); err == nil {
			var j struct {
				MaxLen, TabLen                                int
				ShortenComments, ReformatTags, ChainSplitDots bool
			}
			if err := json.Unmarshal([]byte(strings.ReplaceAll(string(data), "{{.dotFile}}", `""`)), &j); err != nil {
				t.Fatal(err)
			}
			cfg = lines.Config{MaxLen: j.MaxLen, TabLen: j.TabLen, ShortenComment: j.ShortenComments, ReformatTags: j.ReformatTags, ChainSplitDots: j.ChainSplitDots}
		}
		src, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(in + ".golden")
		if err != nil {
			continue
		}
		ran++
		got, err := lines.Process(src, cfg)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(in), err)
			continue
		}
		if _, err := parser.ParseFile(token.NewFileSet(), "x.go", got, parser.ParseComments); err != nil {
			t.Errorf("%s: output does not parse: %v", filepath.Base(in), err)
		}
		if bytes.Equal(got, want) {
			same++
		} else {
			t.Errorf("differs from golines v0.16.0's golden: %s", filepath.Base(in))
		}
	}
	t.Logf("golines goldens: %d of %d byte-identical", same, ran)
}
