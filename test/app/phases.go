package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	phaseOnce sync.Once
	phaseFile *os.File
)

func phaseLog() *os.File {
	phaseOnce.Do(func() {
		path := os.Getenv("VXTEST_PHASES")
		if path == "" {
			return
		}
		if f, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600); err == nil {
			phaseFile = f
		}
	})
	return phaseFile
}

var phaseMu sync.Mutex

func phase(pkg, event string) {
	f := phaseLog()
	if f == nil {
		return
	}
	phaseMu.Lock()
	defer phaseMu.Unlock()
	fmt.Fprintf(f, "%d\t%s\t%s\n", time.Now().UnixMicro(), event, pkg)
}
