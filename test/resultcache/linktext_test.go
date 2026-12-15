package resultcache

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLinkTextIsEmptyForWhatIsNotALink(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "in.txt")
	if err := os.WriteFile(file, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"file": file, "dir": root, "missing": filepath.Join(root, "gone")} {
		if got, err := linkText(p); got != "" || err != nil {
			t.Errorf("%s: linkText = %q, %v; want empty and no error", name, got, err)
		}
	}
}

func TestLinkTextNamesTheTargetOfALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symlink needs a privilege")
	}
	root := t.TempDir()
	link := filepath.Join(root, "l")
	if err := os.Symlink("target", link); err != nil {
		t.Fatal(err)
	}
	if got, err := linkText(link); got != "target" || err != nil {
		t.Errorf("linkText = %q, %v; want target", got, err)
	}
}
