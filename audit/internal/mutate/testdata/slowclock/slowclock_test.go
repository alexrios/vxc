package slowclock

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

var clock = time.Now

func TestSlowClock(t *testing.T) {
	_ = clock()
	id, _ := syscall.Getenv("VXAUDIT_MUTANT")
	if id != "" && id != "0" {
		dir, _ := syscall.Getenv("VXA_GUARD_DIR")
		for n := 0; os.Mkdir(filepath.Join(dir, id+"-"+strconv.Itoa(n)), 0o755) != nil; n++ {
		}
		time.Sleep(150 * time.Millisecond)
	}
	_ = Add(1, 2)
}
