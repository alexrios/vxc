package resultcache

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func descendantKey(t *testing.T, root string) string {
	t.Helper()
	s := Results{Root: root}
	var ins []Input
	for _, op := range []string{"open", "stat"} {
		for _, n := range []string{"go.mod", "go.sum"} {
			ins = append(ins, Input{Op: DescendantOp(op, n), Name: n})
		}
	}
	k, err := s.inputsKey(sum("k"), Normalize(ins))
	if err != nil {
		t.Fatal(err)
	}
	return k.String()
}

func TestDescendantReadsOfGoModAndGoSumAreKeyedByMeaning(t *testing.T) {
	dir := t.TempDir()
	put := func(mod, sumText string) {
		for n, c := range map[string]string{"go.mod": mod, "go.sum": sumText} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	const mod = "module example.com/m\n\ngo 1.22\n\nrequire example.com/a v1.0.0\n"
	const gosum = "example.com/a v1.0.0 h1:x\nexample.com/a v1.0.0/go.mod h1:y\n"
	put(mod, gosum)
	base := descendantKey(t, dir)
	same := []struct{ name, mod, sum string }{
		{"a comment is added to go.mod", mod + "\n// edit 1\n", gosum},
		{"a go.sum line is duplicated", mod, gosum + "example.com/a v1.0.0/go.mod h1:y\n"},
		{"go.sum lines are reordered", mod, "example.com/a v1.0.0/go.mod h1:y\nexample.com/a v1.0.0 h1:x\n"},
	}
	for _, c := range same {
		put(c.mod, c.sum)
		if got := descendantKey(t, dir); got != base {
			t.Errorf("%s: the key must not change", c.name)
		}
	}
	diff := []struct{ name, mod, sum string }{
		{"a requirement changes version", "module example.com/m\n\ngo 1.22\n\nrequire example.com/a v1.1.0\n", gosum},
		{"a requirement is added", mod + "require example.com/b v1.0.0\n", gosum},
		{"a go.sum line is added", mod, gosum + "example.com/b v1.0.0 h1:z\n"},
		{"the go directive changes", "module example.com/m\n\ngo 1.23\n\nrequire example.com/a v1.0.0\n", gosum},
	}
	for _, c := range diff {
		put(c.mod, c.sum)
		if got := descendantKey(t, dir); got == base {
			t.Errorf("%s: the key must change", c.name)
		}
	}
}

func TestDirectReadsOfGoModStayKeyedByContent(t *testing.T) {
	dir := t.TempDir()
	s := Results{Root: dir}
	key := func() string {
		k, err := s.inputsKey(sum("k"), []Input{{Op: "open", Name: "go.mod"}})
		if err != nil {
			t.Fatal(err)
		}
		return k.String()
	}
	write := func(c string) {
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("module m\n")
	a := key()
	write("module m\n// c\n")
	if key() == a {
		t.Fatal("a direct read of go.mod must still see a comment")
	}
}

func TestSourceKeyOfAGoModIgnoresCommentsAndOrder(t *testing.T) {
	hash := func(mod string) string {
		var s Sources
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		if err := s.hashGoMod(h, dir); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	const mod = "module m\n\ngo 1.22\n\nrequire (\n\ta.com/x v1.0.0\n\tb.com/y v1.0.0\n)\n"
	if hash(mod) != hash(mod+"\n// c\n") || hash(mod) != hash("module m\n\ngo 1.22\n\nrequire (\n\tb.com/y v1.0.0\n\ta.com/x v1.0.0\n)\n") {
		t.Fatal("a comment or a requirement order must not change the source key")
	}
	if hash(mod) == hash(strings.Replace(mod, "b.com/y v1.0.0", "b.com/y v1.0.1", 1)) {
		t.Fatal("a requirement version must change the source key")
	}
}
