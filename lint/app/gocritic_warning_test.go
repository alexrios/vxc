package app_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic"
)

func TestGocriticInactiveWarningOnCacheHit(t *testing.T) {
	const inactive = `level=warning msg="[linters_context] ruleguard: settings were provided for disabled check \"gocritic\""`
	const redundant = `level=warning msg="[linters_context] gocritic: no need to disable check \"ruleguard\": it's already disabled"`
	for _, explicit := range []bool{false, true} {
		for _, off := range []string{"", "prefilter"} {
			t.Run("explicit="+map[bool]string{false: "no", true: "yes"}[explicit]+"/off="+off, func(t *testing.T) {
				dir := t.TempDir()
				t.Chdir(dir)
				settings := "    gocritic:\n      settings:\n        ruleguard: {rules: rules.go}\n"
				want := []string{inactive}
				if explicit {
					settings += "      disabled-checks: [ruleguard]\n"
					want = []string{redundant, inactive}
				}
				write(t, dir, map[string]string{
					"go.mod":        "module example.com/m\n\ngo 1.26\n",
					".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gocritic]\n  settings:\n" + settings,
					"a.go":          "package p\n",
				})
				args := []string{"-delegate=false", "-cache-dir", t.TempDir()}
				if off != "" {
					args = append(args, "-typed-off="+off)
				}
				args = append(args, ".")
				for run := range 2 {
					var out, stderr, warnings strings.Builder
					restore := gocritic.SetWarnings(&warnings)
					code := app.Tool{Host: typedhost.Host{}}.Main("vxlint", args, &out, &stderr)
					restore()
					if code != 0 {
						t.Fatalf("run %d: exit %d\n%s%s", run, code, &out, &stderr)
					}
					var got []string
					for _, line := range strings.Split(warnings.String()+stderr.String(), "\n") {
						if strings.HasPrefix(line, "level=warning") {
							got = append(got, line)
						}
					}
					if strings.Join(got, "\n") != strings.Join(want, "\n") {
						t.Errorf("run %d: warnings\n%s\nwant\n%s", run, strings.Join(got, "\n"), strings.Join(want, "\n"))
					}
				}
			})
		}
	}
}
