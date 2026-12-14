package envprobe

import (
	"os"
	"testing"
)

func TestLogHome(t *testing.T) {
	f, err := os.OpenFile(os.Getenv("VXFIX_ENVLOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(os.Getenv("HOME") + "|" + os.Getenv("TMPDIR") + "\n")
}
