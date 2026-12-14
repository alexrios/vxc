package procprobe

import (
	"os"
	"runtime"
	"strconv"
	"testing"
)

func TestLogProcs(t *testing.T) {
	f, err := os.OpenFile(os.Getenv("VXFIX_PROCLOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(strconv.Itoa(runtime.GOMAXPROCS(0)) + "\n")
}
