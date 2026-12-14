package mutate

import (
	"fmt"
	"os"
	"sync"

	"github.com/versatile-sh/vxc/audit/internal/hostenv"
)

var vtraceMu sync.Mutex

func vtracef(env hostenv.Env, format string, args ...any) {
	vtraceFile := env.Get("VXAUDIT_VERDICT_TRACE")
	if vtraceFile == "" {
		return
	}
	vtraceMu.Lock()
	defer vtraceMu.Unlock()
	f, err := os.OpenFile(vtraceFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}
