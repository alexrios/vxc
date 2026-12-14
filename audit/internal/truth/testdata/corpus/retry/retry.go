package retry

import (
	"errors"
	"time"
)

var ErrTransient = errors.New("retry: transient")

const maxDelay = 30 * time.Second

func Cap(d time.Duration) time.Duration {
	return min(d, maxDelay)
}

func Backoff(attempt int, base time.Duration) time.Duration {
	attempt = max(0, min(attempt, 20))
	return Cap(base << attempt)
}

func IsRetryable(err error) bool {
	return errors.Is(err, ErrTransient)
}

func Do(attempts int, base time.Duration, sleep func(time.Duration), fn func() error) error {
	var err error
	for i := range attempts {
		err = fn()
		if err == nil || !IsRetryable(err) {
			return err
		}
		if i < attempts-1 {
			sleep(Backoff(i, base))
		}
	}
	return err
}
