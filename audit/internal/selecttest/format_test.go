package selecttest

import "testing"

func TestFormatKeepsFreshPackagesWhole(t *testing.T) {
	res := Result{Tests: []Choice{{Package: "m/a", Name: "TestA"}}, Fresh: []string{"m/new"}}
	text, err := Format(res, "go-test")
	if err != nil || text != "go test m/a -run '^(TestA)$'\ngo test m/new\n" {
		t.Fatalf("go-test = %q %v", text, err)
	}
	list, _ := Format(res, "list")
	if list != "m/a.TestA\nm/new\n" {
		t.Fatalf("list = %q", list)
	}
}
