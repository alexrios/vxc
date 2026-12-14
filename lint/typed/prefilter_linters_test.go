package typed_test

import (
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
)

func TestPrefilterSkipsExptostdWithoutItsImports(t *testing.T) {
	dir := fixture(t)
	as, err := typed.Select([]string{"exptostd"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := typed.Run(t.Context(), typed.Options{
		Dir:       dir,
		Patterns:  []string{"./..."},
		Analyzers: as,
		Loader:    typed.GoList{},
		Workers:   2,
		Version:   "v1",
		Levers:    typed.AllLevers(),
	})
	if err != nil || len(res.Errors) > 0 {
		t.Fatal(err, res.Errors)
	}
	if res.Stats.Roots == 0 || res.Stats.Prefilter != res.Stats.Roots {
		t.Fatalf("exptostd prefiltered %d of %d roots, expected all roots skipped", res.Stats.Prefilter, res.Stats.Roots)
	}
}
