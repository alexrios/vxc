package main

import (
	"io"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func TestParseFlagsOperators(t *testing.T) {
	o, err := parseFlags([]string{"-mutate", "-operators", "cond,boundary"}, io.Discard)
	if err != nil || o.operators != "cond,boundary" {
		t.Fatalf("operators = %q, err = %v", o.operators, err)
	}
	if o, err = parseFlags(nil, io.Discard); err != nil || o.operators != engine.DefaultOperators {
		t.Fatalf("default operators = %q, err = %v", o.operators, err)
	}
	if _, err := parseFlags([]string{"-mutate", "-operators", "all"}, io.Discard); err != nil {
		t.Fatalf("all: %v", err)
	}
	for _, args := range [][]string{{"-mutate", "-operators", "nope"}, {"-operators", "cond"}} {
		if _, err := parseFlags(args, io.Discard); err == nil {
			t.Errorf("%v: want error", args)
		}
	}
}
