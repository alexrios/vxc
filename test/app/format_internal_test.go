package app

import (
	"path/filepath"
	"testing"
)

func TestAKeptBinaryWrittenUnderAnotherBuildFormatIsNotReused(t *testing.T) {
	dir := t.TempDir()
	env := func() map[string]string { return map[string]string{} }
	old := buildFormat
	t.Cleanup(func() { buildFormat = old })
	buildFormat = "format-a"
	before := cgoCacheKey(t, env(), dir)
	if cgoCacheKey(t, env(), dir) != before {
		t.Fatal("the key must be stable for an unchanged build format")
	}
	b := binaries(filepath.Join(dir, "kept"))
	linkFake(t, b, before, "built by an older engine")
	if !taken(t, b, before) {
		t.Fatal("a binary kept under the current format must be reused")
	}
	buildFormat = "format-b"
	after := cgoCacheKey(t, env(), dir)
	if after == before {
		t.Fatal("a new build format must change the result and kept-binary key")
	}
	if taken(t, b, after) {
		t.Fatal("a binary written under another build format must not be reused")
	}
}
