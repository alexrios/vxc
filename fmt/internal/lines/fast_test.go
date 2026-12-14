package lines_test

import (
	"bytes"
	"go/format"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/internal/lines"
)

var fastInputs = map[string]string{
	"clean":            "package p\n\nfunc f() int { return 1 }\n",
	"unformatted":      "package p\n\nfunc f()  int { return 1 }\n",
	"long":             "package p\n\nfunc f(aaaaaaaaaaaaaaaaaaaa int, bbbbbbbbbbbbbbbbbbbbbbbb int, cccccccccccccccccccccc int, ddddddddddddddddddddd int) {}\n",
	"long string":      "package p\n\nvar s = \"" + strings.Repeat("x", 130) + "\"\n",
	"long comment":     "package p\n\n// " + strings.Repeat("y", 130) + "\nvar s = 1\n",
	"tags":             "package p\n\ntype T struct {\n\tA int `json:\"a\" yaml:\"a\"`\n\tBB int `json:\"bb\" yaml:\"bb\"`\n}\n",
	"annotation":       "package p\n\n// __golines:shorten:5\nvar s = 1\n",
	"block comment":    "package p\n\n/*\n" + strings.Repeat("z", 130) + "\n*/\nvar s = 1\n",
	"imports unsorted": "package p\n\nimport (\n\t\"os\"\n\t\"fmt\"\n)\n\nvar _, _ = os.Args, fmt.Sprint\n",
	"syntax error":     "package p\n\nfunc (\n",
}

func TestProcessGivesGolinesBytes(t *testing.T) {
	for _, comments := range []bool{false, true} {
		cfg := lines.Default()
		cfg.ShortenComment = comments
		for name, src := range fastInputs {
			got, gotErr := lines.Process([]byte(src), cfg)
			want, wantErr := lines.Upstream([]byte(src), cfg)
			if !bytes.Equal(got, want) || (gotErr == nil) != (wantErr == nil) || gotErr != nil && gotErr.Error() != wantErr.Error() {
				t.Errorf("%s comments=%t: Process %q %v, golines %q %v", name, comments, got, gotErr, want, wantErr)
			}
		}
	}
}

func TestACleanFileCostsOneGofmtPass(t *testing.T) {
	src := []byte("package p\n\nimport \"fmt\"\n\nfunc f(a, b int) int {\n\tfmt.Println(a, b)\n\treturn a + b\n}\n")
	one := testing.AllocsPerRun(20, func() { _, _ = format.Source(src) })
	got := testing.AllocsPerRun(20, func() { _, _ = lines.Process(src, lines.Default()) })
	if got > one*1.5 {
		t.Fatalf("Process of a clean file allocates %.0f, one go/format pass %.0f", got, one)
	}
}
