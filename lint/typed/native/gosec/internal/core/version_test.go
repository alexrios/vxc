package core

import (
	"testing"

	host "github.com/versatile-sh/vxc/lint/host/gosec"
)

func TestGoVersionMatchesHosted(t *testing.T) {
	major, minor, patch := GoVersion()
	a, b, c := host.GoVersion()
	if major != a || minor != b || patch != c {
		t.Fatalf("native %d.%d.%d, hosted %d.%d.%d", major, minor, patch, a, b, c)
	}
}

func TestGoVersionComponents(t *testing.T) {
	for input, want := range map[string][3]int{
		"1.19rc2":   {1, 19, 0},
		"1.19beta2": {1, 19, 0},
		"1.19.4":    {1, 19, 4},
		"1.19":      {1, 19, 0},
		"invalid":   {},
	} {
		if got := parseGoVersion(input); got != want {
			t.Errorf("%q: got %v, want %v", input, got, want)
		}
	}
}

func TestLookupEnvReadsTheEnvironmentTheHostHandsIn(t *testing.T) {
	env := []string{"GOSECGOVERSION=go1.19.4", "PATH=/bin", "GOSECGOVERSION=go1.20"}
	if v, ok := lookupEnv(env, "GOSECGOVERSION"); !ok || v != "go1.20" {
		t.Fatalf("got %q %v, want the last GOSECGOVERSION", v, ok)
	}
	if _, ok := lookupEnv(nil, "GOSECGOVERSION"); ok {
		t.Fatal("an empty environment has no GOSECGOVERSION")
	}
}
