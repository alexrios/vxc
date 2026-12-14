package migrate

import (
	"reflect"
	"strings"
	"testing"
)

func TestFindInvocations(t *testing.T) {
	bins := []string{"gremlins"}
	cases := []struct {
		line string
		want []string
	}{
		{"      - run: gremlins unleash ./...", []string{"unleash ./..."}},
		{"\t@gremlins unleash -t x && echo ok", []string{"unleash -t x"}},
		{"FOO=1 gremlins unleash", []string{"unleash"}},
		{"name: gremlins unleash", nil},
		{"go install github.com/go-gremlins/gremlins/cmd/gremlins@latest", nil},
		{"cat x | gremlins unleash > out.txt 2>&1", []string{"unleash"}},
		{"sudo /usr/bin/gremlins unleash", []string{"unleash"}},
	}
	for _, c := range cases {
		var got []string
		for _, inv := range findInvocations(c.line, bins) {
			got = append(got, strings.Join(inv.args, " "))
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v want %v", c.line, got, c.want)
		}
	}
}

func TestRegexToGlob(t *testing.T) {
	cases := map[string]string{
		`testdata/`:        "**/testdata/**",
		`_test\.go$`:       "*_test.go",
		`^internal/gen/`:   "internal/gen/**",
		`mock_.*\.go$`:     "*mock_*.go",
		`^cmd/tool\.go$`:   "cmd/tool.go",
		`^internal/(a|b)/`: "",
		`a+`:               "",
	}
	for re, want := range cases {
		got, ok := regexToGlob(re)
		if ok != (want != "") || got != want {
			t.Errorf("%s: got %q,%v want %q", re, got, ok, want)
		}
	}
}
