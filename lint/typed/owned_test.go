package typed

import (
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/lint/host"
	"github.com/versatile-sh/vxc/lint/typed/native"
	"github.com/versatile-sh/vxc/lint/typed/native/wslv5"
)

func TestOwnedLintersHaveNoHostedTwin(t *testing.T) {
	for _, l := range native.Owned {
		name := l.Analyzer.Name
		if slices.ContainsFunc(host.Linters, func(h host.Linter) bool { return h.Name == name }) {
			t.Errorf("%s is owned by vxc and still hosted", name)
		}
		if r := Registry[name]; r.Analyzer != l.Analyzer || r.Linter != name || r.Configure == nil {
			t.Errorf("%s: the registry does not run the owned port under its linter name", name)
		}
	}
}

func TestWslV5RunsTheNativePort(t *testing.T) {
	if r := Registry["wsl_v5"]; r.Analyzer != wslv5.Analyzer {
		t.Errorf("wsl_v5 runs %p, want the native port %p", r.Analyzer, wslv5.Analyzer)
	}
	if !slices.ContainsFunc(native.Owned, func(l native.Linter) bool { return l.Analyzer == wslv5.Analyzer }) {
		t.Error("wsl_v5 is not in native.Owned")
	}
}
