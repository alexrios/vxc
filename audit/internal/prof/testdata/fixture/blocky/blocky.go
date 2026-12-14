package blocky

import (
	"sync"
	"time"
)

func Hold(mu *sync.Mutex, d time.Duration) {
	mu.Lock()
	time.Sleep(d)
	mu.Unlock()
}
