package yamlmini

import (
	"reflect"
	"strings"
	"testing"
)

func TestYAMLFlatten(t *testing.T) {
	src := `# comment
a: 1
b:
  c: "x # y"
  d: [p, q]
  e: {}
list:
  - one
  - 'two'
nested:
- k: v
  w: z
- k: v2
empty:
last: 'it''s' # trailing
`
	root, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range Flatten(root) {
		got[l.Key] = strings.Join(l.Values, "|")
	}
	want := map[string]string{
		"a": "1", "b.c": "x # y", "b.d": "p|q", "b.e": "", "list": "one|two",
		"nested": "2 entries", "empty": "", "last": "it's",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestYAMLRejectsUnsupportedConstructs(t *testing.T) {
	for _, src := range []string{"a: &x 1\n", "a: |\n  text\n", "a:\n\tb: 1\n", "a: [1, 2\n"} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestYAMLFlowValueOnItsOwnLine(t *testing.T) {
	root, err := Parse([]byte("tests:\n    []\nlimits:\n    {}\noperators:\n    - all\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range Flatten(root) {
		got[l.Key] = strings.Join(l.Values, "|")
	}
	if got["operators"] != "all" || len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}
