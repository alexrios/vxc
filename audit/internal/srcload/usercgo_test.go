package srcload

import "testing"

func TestUserCgoIgnoresTheStandardLibrary(t *testing.T) {
	std := []Package{{ImportPath: "net", Standard: true, CgoFiles: []string{"cgo_linux.go"}}, {ImportPath: "a", GoFiles: []string{"a.go"}}}
	if UserCgo(std) {
		t.Fatal("a standard library cgo package must not force the fallback")
	}
	if !UserCgo(append(std, Package{ImportPath: "b", CgoFiles: []string{"b.go"}})) {
		t.Fatal("a user cgo package must force the fallback")
	}
}
