package gocritic_test

import (
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/lint/host"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic"
)

func TestConfigureAnswersInvalidSettingsLikeTheHostedLinter(t *testing.T) {
	t.Parallel()
	i := slices.IndexFunc(host.Linters, func(l host.Linter) bool { return l.Name == "gocritic" })
	for _, m := range []map[string]any{
		{"enable-all": true, "disable-all": true},
		{"enabled-checks": []any{"noSuchChecker"}},
		{"settings": map[string]any{"elseif": map[string]any{"noSuchParam": true}}},
		{"enable-all": "yes"},
	} {
		_, want := host.Linters[i].Configure(m)
		_, got := gocritic.Configure(m)
		if want == nil || got == nil || want.Error() != got.Error() {
			t.Errorf("%v: hosted error %v, native error %v", m, want, got)
		}
	}
}

func TestTheDefaultAnalyzerIsNamedLikeTheHostedOne(t *testing.T) {
	t.Parallel()
	if gocritic.Analyzer.Name != "gocritic" {
		t.Fatalf("name %q", gocritic.Analyzer.Name)
	}
}
