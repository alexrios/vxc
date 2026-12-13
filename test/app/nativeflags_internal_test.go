package app

import (
	"slices"
	"testing"
)

func TestNativeInstrumentReadsVetLikeGoTest(t *testing.T) {
	cases := []struct {
		goflags string
		cmdline []string
		ok      bool
		off     bool
		flags   []string
	}{
		{"", nil, true, false, nil},
		{"-vet=off", nil, true, true, nil},
		{"-vet=off", []string{"-vet", "printf,bools"}, true, false, []string{"-printf", "-bools"}},
		{"", []string{"-vet=all"}, true, false, nil},
		{"-vet=", nil, true, false, nil},
		{"-vet", nil, false, false, nil},
	}
	for _, c := range cases {
		in, ok := nativeInstrument(c.goflags, c.cmdline, "/d", []string{"m/p"}, true)
		if ok != c.ok {
			t.Errorf("%q %q: ok %v, want %v", c.goflags, c.cmdline, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if (in.Vet == nil) != c.off || in.Vet != nil && c.flags != nil && !slices.Equal(in.Vet.Flags, c.flags) {
			t.Errorf("%q %q: vet %+v, want off %v flags %v", c.goflags, c.cmdline, in.Vet, c.off, c.flags)
		}
	}
}

func TestNativeInstrumentReadsGoflagsLikeTheGoCommand(t *testing.T) {
	cases := []struct {
		goflags string
		cmdline []string
		ok      bool
		tags    []string
		race    bool
	}{
		{"", nil, true, nil, false},
		{"-tags=a,b -race", nil, true, []string{"a", "b"}, true},
		{"'-tags=a b' -modcacherw -buildvcs=false", nil, true, []string{"a", "b"}, false},
		{"-tags=a", []string{"-tags", "c"}, true, []string{"c"}, false},
		{"-race", []string{"-race=false"}, true, nil, false},
		{"-gcflags=all=-N -ldflags=-X=a.b=c -trimpath -pgo=off", nil, true, nil, false},
		{"-cover", nil, true, nil, false},
		{"-mod=vendor", nil, false, nil, false},
		{"-compiler=gc", nil, false, nil, false},
		{"-tags", nil, false, nil, false},
		{"'-tags=a", nil, false, nil, false},
		{"tags=a", nil, false, nil, false},
		{"-count=1 -short -json", nil, true, nil, false},
		{"-tags='a b'", nil, false, nil, false},
		{"-modfile=alt.mod", nil, false, nil, false},
		{"", []string{"-modfile=alt.mod"}, false, nil, false},
		{"", []string{"-mod", "mod"}, false, nil, false},
		{"-mod=mod", nil, false, nil, false},
	}
	for _, c := range cases {
		in, ok := nativeInstrument(c.goflags, c.cmdline, "/d", []string{"m/p"}, true)
		if ok != c.ok || ok && (!slices.Equal(in.Tags, c.tags) || in.Race != c.race) {
			t.Errorf("%q %q: ok %v tags %v race %v, want ok %v tags %v race %v", c.goflags, c.cmdline, ok, in.Tags, in.Race, c.ok, c.tags, c.race)
		}
	}
}
