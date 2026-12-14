package app

import (
	"slices"
	"testing"

	fmtconfig "github.com/versatile-sh/vxc/fmt/config"
	"github.com/versatile-sh/vxc/lint/coverage"
)

func TestNativeFormattersAreVxfmtInCoverage(t *testing.T) {
	inv, err := coverage.Load()
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]coverage.Status{}
	for _, l := range inv.Linters {
		if l.Kind == "formatter" {
			status[l.Name] = l.Status
		}
	}
	if len(nativeFormatters) != len(fmtconfig.Order) || len(status) != len(nativeFormatters) {
		t.Fatalf("formatter lists disagree: vxlint %v, vxfmt %v, coverage %v", nativeFormatters, fmtconfig.Order, status)
	}
	for _, n := range fmtconfig.Order {
		if !slices.Contains(nativeFormatters, n) {
			t.Errorf("vxlint does not run %s natively", n)
		}
		if status[n] != coverage.Vxfmt {
			t.Errorf("vxfmt formats %s itself but lint/coverage/golangci.json marks it %q, so the option gate (bench/conformance/optionparity) never runs its settings: mark it vxfmt", n, status[n])
		}
	}
}
