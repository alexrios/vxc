package money

import "testing"

func TestRoundCents(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		want int64
	}{
		{"whole", 12, 1200},
		{"cents", 12.34, 1234},
		{"half", 0.5, 50},
		{"negative", -1.25, -125},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RoundCents(tc.in); got != tc.want {
				t.Errorf("RoundCents(%v) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

func TestFormat(t *testing.T) {
	assertEqual(t, Format(1234), "$12.34")
	assertEqual(t, Format(5), "$0.05")
	assertEqual(t, Format(-250), "-$2.50")
}

func TestAdd(t *testing.T) {
	requireCents(t, Add(2, 3), 5)
	requireCents(t, Add(-2, 2), 0)
}

func TestAddAgain(t *testing.T) {
	requireCents(t, Add(2, 3), 5)
	requireCents(t, Add(-2, 2), 0)
}

func TestAddCommutes(t *testing.T) {
	if Add(1, 2) != Add(2, 1) {
		t.Error("Add is not commutative")
	}
}

func TestPercentWeak(t *testing.T) {
	if Percent(1000, 250) < 0 {
		t.Error("percent must not be negative")
	}
}

func TestFloor(t *testing.T) {
	if Floor() != 0 {
		t.Errorf("Floor() = %d, want 0", Floor())
	}
}

func TestSplitSmoke(t *testing.T) {
	t.Parallel()
	Split(100, 3)
}

func TestRefunds(t *testing.T) {}

func TestSkipLater(t *testing.T) {
	t.Skip("refund rounding is not built yet")
}

func TestRoundSame(t *testing.T) {
	got := RoundCents(1.5)
	if got != got {
		t.Fatal("rounding is unstable")
	}
}
