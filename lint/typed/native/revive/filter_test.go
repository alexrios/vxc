package revive

import "testing"

func TestEmptyExclusionsMatchNothing(t *testing.T) {
	exclude, err := exclusions(nil)
	if err != nil {
		t.Fatal(err)
	}
	if exclude == nil || exclude("example.go") || exclude("example_test.go") {
		t.Fatal("empty exclusions must return a filter that matches no files")
	}
}
