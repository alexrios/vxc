package strutil_test

import (
	"fmt"
	"testing"

	"example.com/corpus/strutil"
)

func ExampleSlug() {
	fmt.Println(strutil.Slug("Hello, World!"))
	// Output: hello-world
}

func ExampleReverse() {
	fmt.Println(strutil.Reverse("abc"))
	// Output: cba
}

func ExampleWordCount() {
	fmt.Println(strutil.WordCount("a b c"))
}

func TestExternalTruncate(t *testing.T) {
	if got := strutil.Truncate("abcdef", 4); got != "abc…" {
		t.Errorf("Truncate = %q", got)
	}
}
