package engine

import (
	"strings"
	"testing"
)

func TestPosMapRoundTripsUntouchedAndInnerText(t *testing.T) {
	orig := []byte("package p\n\nfunc f(a, b int) int {\n\treturn a + b\n}\n")
	start := strings.Index(string(orig), "a + b")
	edits := []Edit{{Start: start, End: start + len("a + b"), ID: 1, Wrap: func(id int, inner string) string {
		return "func() int { if vxauditMutant() == 1 { return 0 }; return " + inner + " }()"
	}}}
	out, spans := ApplyEditsSpans(orig, edits)
	pm := NewPosMap(orig, out, spans)
	rewritten := string(out)
	for _, token := range []string{"package", "func f", "a + b", "}\n"} {
		at := strings.LastIndex(rewritten, token)
		want := strings.LastIndex(string(orig), token)
		line, col := lineCol(out, at)
		wantLine, wantCol := lineCol(orig, want)
		gotLine, gotCol := pm.Original(line, col)
		if gotLine != wantLine || gotCol != wantCol {
			t.Fatalf("%q: got %d:%d, want %d:%d", token, gotLine, gotCol, wantLine, wantCol)
		}
	}
}

func TestPosMapClampsSynthesisedTextToOriginalEdges(t *testing.T) {
	orig := []byte("package p\n\nfunc f(a int) int { return a }\n")
	start := strings.Index(string(orig), "a }")
	edits := []Edit{{Start: start, End: start + 1, ID: 1, Wrap: func(id int, inner string) string {
		return "(vxauditMutant() == 1 || (" + inner + "))"
	}}}
	out, spans := ApplyEditsSpans(orig, edits)
	pm := NewPosMap(orig, out, spans)
	prefix := strings.Index(string(out), "vxauditMutant")
	line, col := lineCol(out, prefix)
	wantLine, wantCol := lineCol(orig, start)
	gotLine, gotCol := pm.Original(line, col)
	if gotLine != wantLine || gotCol != wantCol {
		t.Fatalf("prefix: got %d:%d, want %d:%d", gotLine, gotCol, wantLine, wantCol)
	}
	suffix := strings.LastIndex(string(out), "))")
	line, col = lineCol(out, suffix)
	wantLine, wantCol = lineCol(orig, start+1)
	gotLine, gotCol = pm.Original(line, col)
	if gotLine != wantLine || gotCol != wantCol {
		t.Fatalf("suffix: got %d:%d, want %d:%d", gotLine, gotCol, wantLine, wantCol)
	}
}

func lineCol(src []byte, off int) (int, int) {
	line, last := 1, 0
	for i := 0; i < off; i++ {
		if src[i] == '\n' {
			line, last = line+1, i+1
		}
	}
	return line, off - last + 1
}
