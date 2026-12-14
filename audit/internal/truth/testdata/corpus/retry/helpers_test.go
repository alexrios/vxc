package retry

import "time"

func noSleep(time.Duration) {}

func okFn() error { return nil }
