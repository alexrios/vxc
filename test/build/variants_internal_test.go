package build

import (
	"errors"
	"testing"
)

func TestAVariantThatCarriesAnObjectFileIsLeftToGoTestC(t *testing.T) {
	b := &Batch{deps: map[string]listed{"example.com/m/dep": {listedVet: listedVet{GoFiles: []string{"dep.go"}, SysoFiles: []string{"dep_linux_amd64.syso"}}}}}
	err := b.buildVariant(t.Context(), compiler{}, Instrument{}, nil, "example.com/m/dep", importcfg{}, t.TempDir())
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}
