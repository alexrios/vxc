package gocritic

import (
	"maps"
	"slices"
	"testing"

	"github.com/go-critic/go-critic/linter"

	host "github.com/versatile-sh/vxc/lint/host/gocritic"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestRegistryCoversEveryChecker(t *testing.T) {
	if _, err := Configure(map[string]any{"enable-all": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.Linter(typedapi.GocriticSettings{EnableAll: true}); err != nil {
		t.Fatal(err)
	}
	all := linter.GetCheckersInfo()
	infos := checkerInfo()
	if len(infos) != len(all) {
		t.Fatalf("got %d checker entries, want %d", len(infos), len(all))
	}
	for i, info := range all {
		got := infos[i]
		if got.Name != info.Name || !slices.Equal(got.Tags, info.Tags) || !maps.EqualFunc(got.Params, info.Params, func(a, b *linter.CheckerParam) bool { return a.Value == b.Value }) {
			t.Errorf("checker %d: metadata differs for %s", i, info.Name)
		}
	}
	checks, rules := checkers(), ruleguardCheckers()
	if got := len(checks) + len(rules) + 1; got != len(all) {
		t.Fatalf("registered %d of %d checkers", got, len(all))
	}
	for _, info := range all {
		if checks[info.Name] == nil && rules[info.Name].check == nil && info.Name != "ruleguard" {
			t.Errorf("missing %s", info.Name)
		}
	}
	t.Logf("%d checkers, including %d embedded rules", len(all), len(rules))
}
