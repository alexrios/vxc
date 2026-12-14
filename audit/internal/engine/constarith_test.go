package engine

import (
	"strings"
	"testing"
)

func TestConstArithCoversArrayLengthsAndConstDeclarations(t *testing.T) {
	src := "package demo\n\nconst size = 16 * 16\n\nfunc F() int {\n\tvar buf [36 + 9]byte\n\treturn len(buf)\n}\n"
	typed, err := TypeCheck("demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range ConstArith(typed.Fset, []byte(src), typed.Files["demo.go"], typed) {
		got[s.Original] = applyReal(src, s.Real)
	}
	if len(got) != 2 {
		t.Fatalf("sites = %v, want the const declaration and the array length", got)
	}
	for orig, want := range map[string]string{"36 + 9": "var buf [36 - 9]byte", "16 * 16": "const size = 16 / 16"} {
		if out := got[orig]; !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
			t.Errorf("%s: mutant %q lacks %q", orig, out, want)
		}
	}
}
