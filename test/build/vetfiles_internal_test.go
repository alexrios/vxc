package build

import "testing"

func TestPlainTagsLeavesWhatVetMayReportToGoVet(t *testing.T) {
	for text, want := range map[string]bool{
		"": true,
		"#include \"textflag.h\"\n\nTEXT ·f(SB), 0, $0\n\tRET\n":                   true,
		"// Copyright\n\n//go:build amd64 && !purego\n\n#include \"textflag.h\"\n": true,
		"//go:build amd64\n// +build amd64\n\n":                                    false,
		"#include \"textflag.h\"\n\n//go:build amd64\n":                            false,
		"//go:build amd64\n//go:build arm64\n":                                     false,
		"//go:build amd64 &&\n":                                                    false,
		"//go:debug x=y\n":                                                         false,
		"/* a */\n//go:build amd64\n":                                              false,
	} {
		if got := plainTags(text); got != want {
			t.Errorf("%q: got %t, want %t", text, got, want)
		}
	}
}
