package contextcheck

import (
	"bytes"
	"fmt"
	"testing"
)

func TestFactEncodingIsStable(t *testing.T) {
	f := ctxFact{}
	for i := range 300 {
		f[fmt.Sprintf("pkg.F%d", i)] = resInfo{Valid: i%2 == 0, Funcs: []string{"a", "b"}, EntryType: entryType(i % 3)}
	}
	first, err := f.GobEncode()
	if err != nil {
		t.Fatal(err)
	}
	for range 30 {
		again, _ := f.GobEncode()
		if !bytes.Equal(first, again) {
			t.Fatal("fact bytes differ between encodings")
		}
	}
	var back ctxFact
	if err := back.GobDecode(first); err != nil || len(back) != len(f) {
		t.Fatalf("round trip: %v, %d keys", err, len(back))
	}
}
