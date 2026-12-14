package insights

import (
	"reflect"
	"strings"
	"testing"
)

const goTestStream = `{"Action":"run","Package":"ex/p","Test":"TestA"}
{"Action":"pass","Package":"ex/p","Test":"TestA","Elapsed":0.25}
{"Action":"run","Package":"ex/p","Test":"TestB"}
{"Action":"fail","Package":"ex/p","Test":"TestB","Elapsed":0.5}
{"Action":"pass","Package":"ex/p","Test":"TestB","Elapsed":0.1}
{"Action":"run","Package":"ex/p","Test":"TestC/sub"}
{"Action":"pass","Package":"ex/p","Test":"TestC/sub","Elapsed":0.01}
{"Action":"output","Package":"ex/p","Output":"PASS\n"}
{"Action":"fail","Package":"ex/p","Test":"TestD","Elapsed":0.02}
{"Action":"pass","Package":"ex/p","Elapsed":1}
`

func TestParseGoTestJSONCountsTopLevelTests(t *testing.T) {
	got, err := ParseGoTestJSON(strings.NewReader(goTestStream))
	if err != nil {
		t.Fatal(err)
	}
	want := map[Key]Counts{
		{"ex/p", "TestA"}: {Pass: 1, ElapsedMS: 250},
		{"ex/p", "TestB"}: {Pass: 1, Fail: 1, ElapsedMS: 500},
		{"ex/p", "TestD"}: {Fail: 1, ElapsedMS: 20},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseGoTestJSON = %+v, want %+v", got, want)
	}
}

func TestParseGoTestJSONRejectsGarbage(t *testing.T) {
	if _, err := ParseGoTestJSON(strings.NewReader("{not json")); err == nil {
		t.Fatal("want error for malformed stream")
	}
}

func TestCountsOutcome(t *testing.T) {
	cases := map[string]struct {
		c    Counts
		want string
	}{
		"pass":  {Counts{Pass: 3}, Pass},
		"fail":  {Counts{Fail: 2}, Fail},
		"flaky": {Counts{Pass: 1, Fail: 1}, Flaky},
	}
	for name, c := range cases {
		if got := c.c.Outcome(); got != c.want {
			t.Fatalf("%s: Outcome = %q, want %q", name, got, c.want)
		}
	}
}

func TestNewTestsFindsAddedTestFunctions(t *testing.T) {
	diff := `diff --git a/svc/x_test.go b/svc/x_test.go
--- a/svc/x_test.go
+++ b/svc/x_test.go
@@ -1,0 +2,3 @@
+func TestAdded(t *testing.T) {
+func helper() {
+func TestOther_2(t *testing.T) {
diff --git a/gone_test.go b/gone_test.go
--- a/gone_test.go
+++ /dev/null
@@ -1 +0,0 @@
+func TestDeleted(t *testing.T) {
`
	want := []NewTest{{Dir: "./svc", Name: "TestAdded"}, {Dir: "./svc", Name: "TestOther_2"}}
	if got := NewTests(diff); !reflect.DeepEqual(got, want) {
		t.Fatalf("NewTests = %+v, want %+v", got, want)
	}
}
