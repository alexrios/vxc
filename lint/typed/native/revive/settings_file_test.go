package revive_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	host "github.com/versatile-sh/vxc/lint/host/revive"
	"github.com/versatile-sh/vxc/lint/typed/native/revive"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestReviveFileSettingsMatchHosted(t *testing.T) {
	for name, src := range map[string]string{
		"empty":      "",
		"default":    "enableDefaultRules = true\nseverity = 'error'\n[rule.exported]\ndisabled = true",
		"all":        "enable-all-rules = true\nconfidence = 0.45\nwarningCode = 2\n[directive.specify-disable-rule]",
		"configured": "[rule.argument-limit]\narguments = [3]\nexclude = ['TEST', '**/*.pb.go', '~gen/']",
		"invalid":    "[rule.exported]\nexclude = ['~(']",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "revive.toml")
			if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			want, err := host.SettingsFromFile(path)
			got, gotErr := revive.SettingsFromFile(path)
			if err != nil {
				if gotErr == nil || gotErr.Error() != err.Error() {
					t.Fatalf("error %v, want %v", gotErr, err)
				}
				return
			}
			if gotErr != nil {
				t.Fatal(gotErr)
			}
			slices.SortFunc(want.Rules, func(a, b typedapi.ReviveRule) int { return strings.Compare(a.Name, b.Name) })
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}
