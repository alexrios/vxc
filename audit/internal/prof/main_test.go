package prof

import (
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "vxprof-cache-")
	if err != nil {
		os.Exit(1)
	}
	cacheRoot = dir
	Clock = time.Now
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
