package destroy

import (
	"os"
	"testing"
)

func TestWipeKeeps(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := Wipe(wd, "keep"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("destroy.go"); err != nil {
		t.Fatal(err)
	}
}

func TestLockKeeps(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := Lock(wd, "keep"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile("destroy.go"); err != nil {
		t.Fatal(err)
	}
}
