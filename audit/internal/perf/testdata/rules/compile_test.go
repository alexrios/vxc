package rules

import (
	"fmt"
	"regexp"
	"testing"
)

func TestNeg200Once(t *testing.T) {
	re := regexp.MustCompile(`a+`)
	if !re.MatchString("a") {
		t.Fatal("no match")
	}
}

func TestPos200Loop(t *testing.T) {
	for i := 0; i < 3; i++ {
		re := regexp.MustCompile(`a+`)
		if !re.MatchString("a") {
			t.Fatal("no match")
		}
	}
}

func Pos200Helper(s string) bool {
	re := regexp.MustCompile(`a+`)
	return re.MatchString(s)
}

func Neg205TestSetup(n int) string {
	return fmt.Sprintf("%d", n)
}

func Pos205TestLoop(ns []int) []string {
	var out []string
	for n := 0; n < len(ns); n++ {
		out = append(out, fmt.Sprintf("%d", len(ns)*n+len(ns)))
	}
	return out
}
