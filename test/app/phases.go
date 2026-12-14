package app

import (
	"fmt"
	"os"
	"sync"
	"time"
)

var phaseLog = sync.OnceValue(func() *os.File {
	path := os.Getenv("VXTEST_PHASES")
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil
	}
	return f
})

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
