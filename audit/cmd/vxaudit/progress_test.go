package main

import (
	"io"
	"os"
	"testing"
	"time"
)

func TestProgressWriterIsOffUnderQuietOrWithAZeroInterval(t *testing.T) {
	if progressWriter(options{progress: defaultProgress}) != os.Stderr {
		t.Error("progress must go to stderr by default")
	}
	if progressWriter(options{progress: defaultProgress, quiet: true}) != nil {
		t.Error("-q must silence the progress line")
	}
	if progressWriter(options{progress: 0}) != nil {
		t.Error("-progress 0 must silence the progress line")
	}
}

func TestAnUnsetBudgetBecomesTheDefaultOneOnlyForAnOrdinaryMutationRun(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"plain mutation run", []string{"-mutate"}, true},
		{"explicit zero", []string{"-mutate", "-budget", "0"}, false},
		{"explicit budget", []string{"-mutate", "-budget", "5m"}, false},
		{"thorough level", []string{"-mutate", "-level", "thorough"}, false},
		{"thorough flag", []string{"-thorough"}, false},
		{"no mutation", nil, false},
	}
	for _, c := range cases {
		o, err := parseFlags(c.args, io.Discard)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if o.autoBudget != c.want {
			t.Errorf("%s: autoBudget = %t, want %t", c.name, o.autoBudget, c.want)
		}
		if want := time.Duration(0); !c.want && autoBudgetOf(o) != want {
			t.Errorf("%s: default budget %s applied", c.name, autoBudgetOf(o))
		}
	}
	o, _ := parseFlags([]string{"-mutate"}, io.Discard)
	if autoBudgetOf(o) != defaultAutoBudget {
		t.Errorf("default budget = %s, want %s", autoBudgetOf(o), defaultAutoBudget)
	}
}
