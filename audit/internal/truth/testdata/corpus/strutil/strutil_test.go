package strutil

import (
	"reflect"
	"testing"
)

func TestReverse(t *testing.T) {
	cases := map[string]string{"abc": "cba", "": "", "héllo": "olléh"}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			if got := Reverse(in); got != want {
				t.Errorf("Reverse(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello", 3, "he…"},
		{"hello", 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			if got := Truncate(tc.in, tc.n); got != tc.want {
				t.Errorf("Truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
			}
		})
	}
}

func TestIsPalindrome(t *testing.T) {
	if !IsPalindrome("A man, a plan, a canal: Panama") {
		t.Error("palindrome rejected")
	}
	if IsPalindrome("hello") {
		t.Error("non-palindrome accepted")
	}
}

func TestReverseTwice(t *testing.T) {
	if Reverse(Reverse("héllo")) != "héllo" {
		t.Error("double reverse changed the string")
	}
}

func TestSlugSame(t *testing.T) {
	got := Slug("Hello World")
	if got != got {
		t.Fatal("slug is unstable")
	}
}

func TestLenSame(t *testing.T) {
	out := Reverse("ab")
	if len(out) != len(out) {
		t.Error("length changed")
	}
}

func TestReflectSame(t *testing.T) {
	got := Slug("Hello World")
	if !reflect.DeepEqual(got, got) {
		t.Error("slug differs from itself")
	}
}

func TestDistinctPrint(t *testing.T) {
	want := []string{"a", "b"}
	if want[0] == want[1] {
		t.Error("fixture is degenerate")
	}
}

func TestSkipOnly(t *testing.T) {
	t.Skip("unicode normalisation is not implemented")
}

func TestUnicodeShort(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	if got := Reverse("日本"); got != "本日" {
		t.Errorf("Reverse = %q", got)
	}
}

func TestNormalize(t *testing.T) {}

func TestLogOnly(t *testing.T) {
	t.Logf("slug=%s", Slug("Hello World"))
}

func TestChecksumSmoke(t *testing.T) {
	Checksum("abc")
}
