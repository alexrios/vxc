package filler

import (
	"testing"
)

type spy struct{ calls int }

func (s *spy) Send(string) error {
	s.calls++
	return nil
}

func (s *spy) AssertNumberOfCalls(t *testing.T, want int) {
	t.Helper()
	if s.calls != want {
		t.Errorf("calls = %d, want %d", s.calls, want)
	}
}

func noError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeNoError(t *testing.T) {
	if _, err := Normalize("  Hello "); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeViaHelper(t *testing.T) {
	_, err := Normalize("World")
	noError(t, err)
}

func TestTagsNotEmpty(t *testing.T) {
	got := Tags("a b")
	if len(got) == 0 {
		t.Fatal("no tags")
	}
}

func TestIndexNotNil(t *testing.T) {
	got := Index(map[string]int{"a": 1}, "a")
	if got == nil {
		t.Fatal("missing")
	}
}

func TestNotifyMockOnly(t *testing.T) {
	s := &spy{}
	Notify(s, " hi ")
	s.AssertNumberOfCalls(t, 1)
}

func TestTotalGood(t *testing.T) {
	got, err := Total([]int{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if got != 6 {
		t.Errorf("Total = %d, want 6", got)
	}
}

func TestTotalEmptyGood(t *testing.T) {
	if _, err := Total(nil); err != ErrEmpty {
		t.Errorf("err = %v, want ErrEmpty", err)
	}
}
