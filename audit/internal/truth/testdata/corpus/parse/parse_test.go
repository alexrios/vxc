package parse

import (
	"errors"
	"slices"
	"testing"
)

func TestParseKV(t *testing.T) {
	cases := []struct {
		line, key, value string
	}{
		{"a=1", "a", "1"},
		{"  name = Ada  ", "name", "Ada"},
		{"empty=", "empty", ""},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			key, value, err := ParseKV(tc.line)
			if err != nil {
				t.Fatalf("ParseKV(%q): %v", tc.line, err)
			}
			if key != tc.key || value != tc.value {
				t.Errorf("ParseKV(%q) = %q, %q", tc.line, key, value)
			}
		})
	}
}

func TestParseKVError(t *testing.T) {
	_, _, err := ParseKV("novalue")
	if !errors.Is(err, ErrSyntax) {
		t.Errorf("err = %v, want ErrSyntax", err)
	}
}

func TestParseKVStable(t *testing.T) {
	gotKey, _, _ := ParseKV("a=1")
	gotKey2, _, _ := ParseKV("a=1")
	if gotKey != gotKey2 {
		t.Errorf("unstable: %q vs %q", gotKey, gotKey2)
	}
}

func TestParseList(t *testing.T) {
	got := ParseList(" a, b ,,c ")
	if want := []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Errorf("ParseList = %v, want %v", got, want)
	}
}

func TestParseBoolValid(t *testing.T) {
	if _, err := ParseBool("true"); err != nil {
		t.Errorf("ParseBool(true): %v", err)
	}
}

func TestMustIntSmoke(t *testing.T) {
	MustInt("42")
}

func TestMustIntPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustInt(x) did not panic")
		}
	}()
	MustInt("x")
}

func TestParseFloatNaN(t *testing.T) {
	got, _ := ParseFloat("NaN")
	if got == got {
		t.Error("want NaN")
	}
}

func TestParseDurationLater(t *testing.T) {
	t.Parallel()
}
