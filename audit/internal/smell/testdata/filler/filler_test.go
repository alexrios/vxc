package filler

import (
	"errors"
	"testing"

	"example.com/assert"
	"example.com/gomock"
	"example.com/require"
)

type fakeMock struct{ calls int }

func (m *fakeMock) AssertExpectations(t *testing.T) {
	t.Helper()
}

func (m *fakeMock) AssertNumberOfCalls(t *testing.T, n int) {
	t.Helper()
	if m.calls != n {
		t.Errorf("calls = %d, want %d", m.calls, n)
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func equalInt(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

func compareErr(got, want int) error {
	if got != want {
		return errors.New("different")
	}
	return nil
}

func TestOnlyErrNil(t *testing.T) {
	if _, err := Parse("1"); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyErrNilAssigned(t *testing.T) {
	_, err := Parse("1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
}

func TestOnlyNotNil(t *testing.T) {
	got := Lookup("a")
	if got == nil {
		t.Fatal("nil")
	}
}

func TestOnlyLenPositive(t *testing.T) {
	got := Tags("a b")
	if len(got) == 0 {
		t.Fatal("empty")
	}
}

func TestOnlyLenGreater(t *testing.T) {
	got := Tags("a b")
	if !(len(got) > 0) {
		t.Fatal("empty")
	}
}

func TestOnlyErrExpected(t *testing.T) {
	_, err := Parse("x")
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestOnlyCombined(t *testing.T) {
	got, err := Parse("1")
	if err != nil || got == 0 {
		t.Fatal("bad")
	}
}

func TestViaHelper(t *testing.T) {
	_, err := Parse("1")
	noErr(t, err)
}

func TestSubtestsWeak(t *testing.T) {
	for _, in := range []string{"1", "2"} {
		t.Run(in, func(t *testing.T) {
			if _, err := Parse(in); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTestifyNoError(t *testing.T) {
	_, err := Parse("1")
	assert.NoError(t, err)
}

func TestTestifyRequire(t *testing.T) {
	got := Tags("a")
	require.NotNil(t, got)
	assert.NotEmpty(t, got)
}

func TestTestifyTrueLen(t *testing.T) {
	got := Tags("a")
	assert.True(t, len(got) > 0)
}

func TestBoundAsserterWeak(t *testing.T) {
	is := assert.New(t)
	_, err := Parse("1")
	is.NoError(err)
}

func TestMockOnly(t *testing.T) {
	m := &fakeMock{}
	Notify(m)
	m.AssertExpectations(t)
}

func TestMockCalls(t *testing.T) {
	m := &fakeMock{}
	Notify(m)
	m.AssertNumberOfCalls(t, 1)
}

func TestGomockOnly(t *testing.T) {
	ctrl := gomock.NewController(t)
	m := NewMockSender(ctrl)
	m.EXPECT().Send("x").Return(nil)
	Notify(m)
}

func TestRequireNoErrorCall(t *testing.T) {
	require.NoError(t, Close())
}

func TestValueUnused(t *testing.T) {
	v, err := Parse("1")
	if err != nil {
		t.Fatal(err)
	}
}

func TestExpectsFailure(t *testing.T) {
	if _, err := Parse("x"); err == nil {
		t.Error("want an error")
	}
}

func TestLookupAbsentFails(t *testing.T) {
	flags := Merge(base, extra)
	if flags.Lookup("x") == nil {
		t.Fatal("missing")
	}
}

func TestLookupPresentFails(t *testing.T) {
	flags := Merge(base, extra)
	if flags.Lookup("x") != nil {
		t.Fatal("unexpected")
	}
}

func TestGoodErrAndValue(t *testing.T) {
	got, err := Parse("1")
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("got %d", got)
	}
}

func TestGoodHelperValue(t *testing.T) {
	got, err := Parse("1")
	noErr(t, err)
	equalInt(t, got, 1)
}

func TestGoodTestifyValue(t *testing.T) {
	got, err := Parse("1")
	assert.NoError(t, err)
	assert.Equal(t, 1, got)
}

func TestGoodErrIs(t *testing.T) {
	_, err := Parse("x")
	if !errors.Is(err, ErrBad) {
		t.Errorf("err = %v", err)
	}
}

func TestGoodComparerErr(t *testing.T) {
	got, _ := Parse("1")
	if err := compareErr(got, 1); err != nil {
		t.Fatal(err)
	}
}

func TestGoodDiffLen(t *testing.T) {
	got := Tags("a b")
	diff := Diff(got, []string{"a", "b"})
	if len(diff) > 0 {
		t.Errorf("diff %v", diff)
	}
}

func TestGoodProducedArg(t *testing.T) {
	got := Tags("a b")
	if err := Validate(got); err != nil {
		t.Fatal(err)
	}
}

func TestGoodTableWantErr(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantErr bool
	}{{"1", false}} {
		_, err := Parse(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("err = %v", err)
		}
	}
}

func TestGoodStringCompare(t *testing.T) {
	got := Tags("a")
	if got[0] != "a" {
		t.Error("bad")
	}
}

func TestGoodLenExact(t *testing.T) {
	got := Tags("a b")
	if len(got) != 2 {
		t.Error("bad")
	}
}

func TestGoodRunValue(t *testing.T) {
	t.Run("one", func(t *testing.T) {
		if _, err := Parse("1"); err != nil {
			t.Fatal(err)
		}
		if got, _ := Parse("1"); got != 1 {
			t.Error("bad")
		}
	})
}

func TestGoodNamedRun(t *testing.T) {
	t.Run("one", subtest)
}

func TestGoodMockAndValue(t *testing.T) {
	m := &fakeMock{}
	got := Notify(m)
	m.AssertNumberOfCalls(t, 1)
	if got != 1 {
		t.Error("bad")
	}
}

func TestGoodWeakAndMock(t *testing.T) {
	m := &fakeMock{}
	_, err := Parse("1")
	noErr(t, err)
	m.AssertExpectations(t)
}

func TestGoodExpectPanic(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("did not panic")
		}
	}()
	Must("x")
}
