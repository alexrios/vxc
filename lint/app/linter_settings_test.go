package app_test

import (
	"strings"
	"testing"

	fmtapp "github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

func TestGolangciLinterSetupMessages(t *testing.T) {
	t.Setenv("GL_TEST_RUN", "")
	const gofumpt = "level=warning msg=\"[formatter] gofumpt: `extra-rules` is deprecated, please use `extra.group-params` and `extra.clothe-returns` instead.\"\n"
	for _, tc := range []struct {
		name, config, stderr string
		code                 int
	}{
		{"setup order", `  enable: [exhaustive]
  settings:
    exhaustive:
      explicit-exhaustive-switch: true
      explicit-exhaustive-map: true
      check: [switch, map]
      ignore-enum-members: X
      ignore-enum-types: Y
formatters:
  enable: [gofumpt]
  settings:
    gofumpt: {extra-rules: true}
`, `level=warning msg="[linter] exhaustive: the option 'explicit-exhaustive-switch' has been replaced by 'explicit-exhaustive'."
level=warning msg="[linter] exhaustive: the option 'explicit-exhaustive-map' has been replaced by 'explicit-exhaustive'."
level=warning msg="[linter] exhaustive: the value 'map' has been replaced by 'mapliteral'."
level=warning msg="[linter] exhaustive: the option 'ignore-enum-members' has been replaced by 'ignore-constants'."
level=warning msg="[linter] exhaustive: the option 'ignore-enum-types' has been replaced by 'ignore-types'."
` + gofumpt + gofumpt, 0},
		{"native setup between formatter warnings", `  enable: [exhaustruct]
formatters:
  enable: [gofumpt]
  settings:
    gofumpt: {extra-rules: true}
`, gofumpt + `level=warning msg="The linter 'exhaustruct' is deprecated (since v2.13.0) due to: new major version. Replaced by exhaustruct_v5."
` + gofumpt, 0},
		{"misspell", `  enable: [misspell]
  settings:
    misspell:
      extra-words: [{typo: iff}]
`, `level=error msg="[linter] misspell: process extra words: typo (\"iff\") and correction (\"\") fields should not be empty"
`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(fixture(t, map[string]string{
				"a.go":          "package p\n",
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n" + tc.config,
			}))
			var out, stderr strings.Builder
			tool := app.Tool{Host: typedhost.Host{}, Format: fmtapp.Check, Reproduced: fmtapp.Reproduced}
			code := tool.Main("vxlint", []string{"-no-cache", "."}, &out, &stderr)
			want := ""
			if tc.code == 0 {
				want = "0 issues.\n"
			}
			if code != tc.code || out.String() != want || stderr.String() != tc.stderr {
				t.Fatalf("exit %d, stdout %q, stderr %q, want %d, %q, %q", code, out.String(), stderr.String(), tc.code, want, tc.stderr)
			}
		})
	}
}
