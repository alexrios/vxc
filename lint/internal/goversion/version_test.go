package version_test

import (
	_ "embed"
	"fmt"
	"strings"
	"testing"

	version "github.com/versatile-sh/vxc/lint/internal/goversion"
)

//go:embed testdata/recorded.tsv
var recorded string

func TestMatchesRecordedBehaviour(t *testing.T) {
	var n int
	for _, line := range strings.Split(strings.TrimSpace(recorded), "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "N":
			v, err := version.NewVersion(unquote(f[1]))
			got := "ERR"
			if err == nil {
				got = "OK\t" + fmt.Sprintf("%q", v.String())
			}
			if want := strings.Join(f[2:], "\t"); got != want {
				t.Errorf("NewVersion(%s) = %s, want %s", f[1], got, want)
			}
		case "C":
			a, _ := version.NewVersion(unquote(f[1]))
			b, _ := version.NewVersion(unquote(f[2]))
			if got := fmt.Sprintf("%d\t%v", a.Compare(b), a.GreaterThanOrEqual(b)); got != f[3]+"\t"+f[4] {
				t.Errorf("%s vs %s = %s, want %s %s", f[1], f[2], got, f[3], f[4])
			}
		case "M":
			func() {
				defer func() {
					if got := fmt.Sprint(recover()); got != f[1] {
						t.Errorf("Must panic = %q, want %q", got, f[1])
					}
				}()
				version.Must(version.NewVersion("x"))
			}()
		}
		n++
	}
	if n < 2000 {
		t.Fatalf("only %d recorded rows", n)
	}
}

func unquote(s string) string { return s[1 : len(s)-1] }
