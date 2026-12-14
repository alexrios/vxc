package app

import (
	"slices"
	"testing"
)

func TestLiteralPaths(t *testing.T) {
	src := "f, _ := os.Open(\"testdata/x.json\")\nb, _ := os.ReadFile(filepath.Join(\"..\", \"docs\", \"a.md\"))\nos.ReadFile(name)\nos.Stat(`/abs`)\nopts := godog.Options{Format: \"pretty\", Paths: []string{\"../features\", \"local.feature\"}, TestingT: t}\n"
	got := literalPaths(src)
	if want := []string{"testdata/x.json", "../features", "local.feature", "../docs/a.md"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestModuleDelta(t *testing.T) {
	base := "module m\n\ngo 1.22\n\nrequire (\n\ta v1.0.0\n\tb v1.0.0\n)\n"
	cases := []struct {
		name, after string
		want        []string
		ok          bool
	}{
		{"one bump", "module m\n\ngo 1.22\n\nrequire (\n\ta v1.1.0\n\tb v1.0.0\n)\n", []string{"a"}, true},
		{"added and removed", "module m\n\ngo 1.22\n\nrequire (\n\tb v1.0.0\n\tc v1.0.0\n)\n", []string{"a", "c"}, true},
		{"go directive", "module m\n\ngo 1.23\n\nrequire (\n\ta v1.0.0\n\tb v1.0.0\n)\n", nil, false},
		{"replace added", base + "\nreplace a => ./a\n", []string{"a"}, true},
		{"exclude added", base + "\nexclude b v0.9.0\n", []string{"b"}, true},
		{"retract added is inert", base + "\nretract v0.0.1\n", []string{}, true},
		{"godebug added", base + "\ngodebug x=1\n", nil, false},
		{"tool added", base + "\ntool example.com/t\n", nil, false},
		{"toolchain added", "module m\n\ngo 1.22\n\ntoolchain go1.27.3\n\nrequire (\n\ta v1.0.0\n\tb v1.0.0\n)\n", nil, false},
	}
	for _, tc := range cases {
		got, ok := moduleDelta([]byte(base), []byte(tc.after))
		if ok != tc.ok || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q %v, want %q %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := moduleDelta([]byte("module m\n\ngo 1.16\n\nrequire a v1.0.0\n"), []byte("module m\n\ngo 1.16\n\nrequire a v1.1.0\n")); ok {
		t.Error("an unpruned module graph (go < 1.17) must not be a pure bump")
	}
}

func TestModuleDeltaReplaceChange(t *testing.T) {
	before := "module m\n\ngo 1.22\n\nrequire a v1.0.0\n\nreplace a => ./x\n"
	after := "module m\n\ngo 1.22\n\nrequire a v1.0.0\n\nreplace a => ./y\n"
	got, ok := moduleDelta([]byte(before), []byte(after))
	if !ok || !slices.Equal(got, []string{"a"}) {
		t.Errorf("got %q %v", got, ok)
	}
}

func TestSumDelta(t *testing.T) {
	before := "a v1.0.0 h1:x=\na v1.0.0/go.mod h1:y=\nb v1.0.0 h1:z=\n"
	cases := []struct {
		name, after string
		want        []string
	}{
		{"unchanged", before, []string{}},
		{"hash added", before + "c v1.0.0 h1:w=\n", []string{"c"}},
		{"hash removed", "a v1.0.0 h1:x=\na v1.0.0/go.mod h1:y=\n", []string{"b"}},
		{"hash rewritten", "a v1.0.0 h1:other=\na v1.0.0/go.mod h1:y=\nb v1.0.0 h1:z=\n", []string{"a"}},
	}
	for _, tc := range cases {
		got, ok := sumDelta([]byte(before), []byte(tc.after))
		if !ok || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q %v, want %q", tc.name, got, ok, tc.want)
		}
	}
}

func TestSumUsedDelta(t *testing.T) {
	goMod := "module m\n\ngo 1.22\n\nrequire (\n\ta.io v1.0.0\n\tb.io v1.5.0\n)\n\nreplace c.io => ./c\n"
	before := "a.io v1.0.0 h1:x=\na.io v1.0.0/go.mod h1:y=\nb.io v1.5.0 h1:z=\n"
	cases := []struct {
		name, mod, after string
		want             []string
	}{
		{"unchanged", goMod, before, []string{}},
		{"unrequired version added", goMod, before + "a.io v0.9.0 h1:w=\na.io v0.9.0/go.mod h1:v=\nd.io v1.0.0 h1:u=\n", []string{}},
		{"required module line removed", goMod, "a.io v1.0.0 h1:x=\na.io v1.0.0/go.mod h1:y=\n", []string{"b.io"}},
		{"required hash rewritten", goMod, "a.io v1.0.0 h1:other=\na.io v1.0.0/go.mod h1:y=\nb.io v1.5.0 h1:z=\n", []string{"a.io"}},
		{"required go.mod hash rewritten", goMod, "a.io v1.0.0 h1:x=\na.io v1.0.0/go.mod h1:other=\nb.io v1.5.0 h1:z=\n", []string{"a.io"}},
		{"required hash removed", goMod, "a.io v1.0.0 h1:x=\na.io v1.0.0/go.mod h1:y=\n", []string{"b.io"}},
		{"replaced module any version", goMod, before + "c.io v3.0.0 h1:t=\n", []string{"c.io"}},
		{"mixed", goMod, before + "d.io v1.0.0 h1:u=\nb.io v1.5.0/go.mod h1:s=\n", []string{"b.io"}},
		{"unpruned go keeps every change", "module m\n\ngo 1.16\n\nrequire a.io v1.0.0\n", before + "d.io v1.0.0 h1:u=\n", []string{"d.io"}},
		{"unparsable go.mod keeps every change", "module", before + "d.io v1.0.0 h1:u=\n", []string{"d.io"}},
		{"missing go.mod keeps every change", "", before + "d.io v1.0.0 h1:u=\n", []string{"d.io"}},
	}
	for _, tc := range cases {
		got, ok := sumUsedDelta([]byte(before), []byte(tc.after), []byte(tc.mod))
		if !ok || got == nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %#v %v, want %q", tc.name, got, ok, tc.want)
		}
	}
}
