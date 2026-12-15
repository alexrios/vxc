package fixsuite_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/fixsuite"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize"
)

func TestAnalyzersValidate(t *testing.T) {
	analyzers := fixsuite.Analyzers()
	if len(analyzers) != 26 {
		t.Fatalf("len(Analyzers()) = %d, want 26", len(analyzers))
	}
	if err := analysis.Validate(analyzers); err != nil {
		t.Fatalf("analysis.Validate(Analyzers()): %v", err)
	}
	names := make([]string, len(analyzers))
	for i, a := range analyzers {
		names[i] = a.Name
	}
	if !slices.IsSorted(names) {
		t.Fatalf("Analyzers() not sorted by name: %v", names)
	}
	if !slices.Equal(names, fixsuite.Names()) {
		t.Fatalf("Analyzers() names = %v, want %v", names, fixsuite.Names())
	}
}

func TestNamesMatchGoToolFixHelp(t *testing.T) {
	want := []string{
		"any",
		"atomictypes",
		"buildtag",
		"embedlit",
		"errorsastype",
		"forvar",
		"hostport",
		"inline",
		"mapsloop",
		"minmax",
		"newexpr",
		"omitzero",
		"plusbuild",
		"rangeint",
		"reflecttypefor",
		"slicesbackward",
		"slicescontains",
		"slicessort",
		"stditerators",
		"stringsbuilder",
		"stringscut",
		"stringscutprefix",
		"stringsseq",
		"testingcontext",
		"unsafefuncs",
		"waitgroupgo",
	}
	got := fixsuite.Names()
	if !slices.Equal(got, want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}

	out, err := exec.Command("go", "tool", "fix", "help").CombinedOutput()
	if err != nil {
		t.Fatalf("go tool fix help: %v\n%s", err, out)
	}
	var fromTool []string
	inSection := false
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(line) == "Registered analyzers:" {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		if strings.TrimSpace(line) == "" {
			if len(fromTool) > 0 {
				break
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		fromTool = append(fromTool, fields[0])
	}
	slices.Sort(fromTool)
	if !slices.Equal(got, fromTool) {
		t.Fatalf("Names() = %v, go tool fix help = %v", got, fromTool)
	}
}

func TestAllNamesAndDefaultDisabled(t *testing.T) {
	extras := fixsuite.DefaultDisabledModernize()
	wantExtras := []string{"importcomment", "reflecttypeassert", "slicesclip"}
	if !slices.Equal(extras, wantExtras) {
		t.Fatalf("DefaultDisabledModernize() = %v, want %v", extras, wantExtras)
	}
	extras[0] = "mutated"
	if !slices.Equal(fixsuite.DefaultDisabledModernize(), wantExtras) {
		t.Fatalf("DefaultDisabledModernize() returned shared backing slice")
	}

	all := fixsuite.AllNames()
	if len(all) != 29 {
		t.Fatalf("len(AllNames()) = %d, want 29", len(all))
	}
	if !slices.IsSorted(all) {
		t.Fatalf("AllNames() not sorted: %v", all)
	}
	for _, name := range append(fixsuite.Names(), wantExtras...) {
		if !slices.Contains(all, name) {
			t.Errorf("AllNames() missing %q", name)
		}
	}
}

func TestResolve(t *testing.T) {
	allModernizeExcept := func(keep ...string) []string {
		var out []string
		for _, name := range modernize.Names() {
			if !slices.Contains(keep, name) {
				out = append(out, name)
			}
		}
		slices.Sort(out)
		return out
	}

	allDefaultModernizeFalse := map[string]bool{}
	for _, name := range modernize.Names() {
		if !slices.Contains(fixsuite.DefaultDisabledModernize(), name) {
			allDefaultModernizeFalse[name] = false
		}
	}

	allDefaultFalse := map[string]bool{}
	for _, name := range fixsuite.Names() {
		allDefaultFalse[name] = false
	}

	allModernizeTrue := map[string]bool{}
	for _, name := range modernize.Names() {
		allModernizeTrue[name] = true
	}

	tests := []struct {
		name        string
		flags       map[string]bool
		wantTyped   []string
		wantDisable []string
	}{
		{
			name:        "empty flags runs all 26 default analyzers",
			flags:       nil,
			wantTyped:   []string{"buildtag", "hostport", "inline", "modernize"},
			wantDisable: []string{"importcomment", "reflecttypeassert", "slicesclip"},
		},
		{
			name:        "single modernize analyzer enabled",
			flags:       map[string]bool{"minmax": true},
			wantTyped:   []string{"modernize"},
			wantDisable: allModernizeExcept("minmax"),
		},
		{
			name:        "single extra modernize analyzer enabled",
			flags:       map[string]bool{"slicesclip": true},
			wantTyped:   []string{"modernize"},
			wantDisable: allModernizeExcept("slicesclip"),
		},
		{
			name:        "single standalone analyzer enabled",
			flags:       map[string]bool{"hostport": true},
			wantTyped:   []string{"hostport"},
			wantDisable: nil,
		},
		{
			name:        "standalone and modernize analyzer enabled together",
			flags:       map[string]bool{"hostport": true, "minmax": true},
			wantTyped:   []string{"hostport", "modernize"},
			wantDisable: allModernizeExcept("minmax"),
		},
		{
			name:        "explicit true ignores explicit false",
			flags:       map[string]bool{"minmax": true, "any": false},
			wantTyped:   []string{"modernize"},
			wantDisable: allModernizeExcept("minmax"),
		},
		{
			name:        "disable one modernize analyzer",
			flags:       map[string]bool{"any": false},
			wantTyped:   []string{"buildtag", "hostport", "inline", "modernize"},
			wantDisable: []string{"any", "importcomment", "reflecttypeassert", "slicesclip"},
		},
		{
			name:        "disable all standalone analyzers",
			flags:       map[string]bool{"buildtag": false, "hostport": false, "inline": false},
			wantTyped:   []string{"modernize"},
			wantDisable: []string{"importcomment", "reflecttypeassert", "slicesclip"},
		},
		{
			name:        "disable all default modernize analyzers omits modernize",
			flags:       allDefaultModernizeFalse,
			wantTyped:   []string{"buildtag", "hostport", "inline"},
			wantDisable: nil,
		},
		{
			name:        "disable all default analyzers returns empty",
			flags:       allDefaultFalse,
			wantTyped:   nil,
			wantDisable: nil,
		},
		{
			name:        "enable all 26 modernize analyzers leaves disable empty",
			flags:       allModernizeTrue,
			wantTyped:   []string{"modernize"},
			wantDisable: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotTyped, gotDisable, err := fixsuite.Resolve(tc.flags)
			if err != nil {
				t.Fatalf("Resolve(%v) unexpected error: %v", tc.flags, err)
			}
			if !slices.Equal(gotTyped, tc.wantTyped) {
				t.Errorf("typedNames = %v, want %v", gotTyped, tc.wantTyped)
			}
			if !slices.Equal(gotDisable, tc.wantDisable) {
				t.Errorf("modernizeDisable = %v, want %v", gotDisable, tc.wantDisable)
			}
		})
	}
}

func TestResolveUnknownAnalyzer(t *testing.T) {
	cases := []struct {
		name  string
		flags map[string]bool
		want  string
	}{
		{
			name:  "unknown enabled",
			flags: map[string]bool{"bogus": true},
			want:  "bogus",
		},
		{
			name:  "unknown disabled",
			flags: map[string]bool{"bogus": false},
			want:  "bogus",
		},
		{
			name:  "modernize group name is not a fix analyzer flag",
			flags: map[string]bool{"modernize": true},
			want:  "modernize",
		},
		{
			name:  "deterministic first unknown name",
			flags: map[string]bool{"zzz": true, "aaa": false},
			want:  "aaa",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := fixsuite.Resolve(tc.flags)
			if err == nil {
				t.Fatalf("Resolve(%v) = nil error, want error containing %q", tc.flags, tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Resolve(%v) error = %q, want substring %q", tc.flags, err.Error(), tc.want)
			}
		})
	}
}
