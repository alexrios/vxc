package selecttest

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseHunksUsesOldSide(t *testing.T) {
	patch := strings.Join([]string{
		"diff --git a/core/core.go b/core/core.go",
		"index 1111..2222 100644",
		"--- a/core/core.go",
		"+++ b/core/core.go",
		"@@ -10 +10 @@ func Triple(n int) int {",
		"-	return n * 3",
		"+	return 3 * n",
		"@@ -20,0 +21,2 @@",
		"+++ this is added content, not a header",
		"+y",
		"",
	}, "\n")
	got := parseHunks(patch)
	want := map[string][]lineRange{"core/core.go": {{Start: 10, End: 10}, {Start: 20, End: 21}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseHunks = %v, want %v", got, want)
	}
}

func TestParseProfileBlockKeepsCountAndLines(t *testing.T) {
	b, err := parseProfileBlock("example.com/fx/core/core.go:5.20,6.9 1 3")
	if err != nil {
		t.Fatal(err)
	}
	want := profileBlock{File: "example.com/fx/core/core.go", StartLine: 5, EndLine: 6, Count: 3}
	if b != want {
		t.Fatalf("parseProfileBlock = %+v, want %+v", b, want)
	}
}

func TestFormatListAndGoTest(t *testing.T) {
	res := Result{Selected: 3, Total: 5, Tests: []Choice{
		{Package: "example.com/fx/core", Name: "TestDouble"},
		{Package: "example.com/fx/core", Name: "TestQuad"},
		{Package: "example.com/fx/app", Name: "TestArea"},
	}}
	list, err := Format(res, "list")
	if err != nil {
		t.Fatal(err)
	}
	if want := "example.com/fx/core.TestDouble\nexample.com/fx/core.TestQuad\nexample.com/fx/app.TestArea\n"; list != want {
		t.Fatalf("list = %q, want %q", list, want)
	}
	goTest, err := Format(res, "go-test")
	if err != nil {
		t.Fatal(err)
	}
	want := "go test example.com/fx/core -run '^(TestDouble|TestQuad)$'\ngo test example.com/fx/app -run '^(TestArea)$'\n"
	if goTest != want {
		t.Fatalf("go-test = %q, want %q", goTest, want)
	}
	if _, err := Format(res, "xml"); err == nil {
		t.Fatal("unknown format accepted")
	}
}

func TestDeclaredTestsNeedsTestSignature(t *testing.T) {
	src := "package x\n\nfunc TestHelper() {}\n\nfunc TestReal(t *testing.T) {}\n\nfunc ExampleOK() {}\n"
	path := t.TempDir() + "/x_test.go"
	if err := writeFile(path, src); err != nil {
		t.Fatal(err)
	}
	names, err := declaredTests(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"TestReal", "ExampleOK"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("declaredTests = %v, want %v", names, want)
	}
}
