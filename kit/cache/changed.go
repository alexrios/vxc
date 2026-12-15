package cache

import (
	"time"
)

const (
	clockSlack = 20 * time.Millisecond
	coarseStep = 2 * time.Second
)

// ChangedSince reports whether the file or directory at path was written, replaced or renamed into place at since or
// later, by the clock of its file system; it is false for a path that is gone.
func ChangedSince(path string, since time.Time) bool {
	st, _, err := statOf(path)
	return err == nil && stampedSince(st.mtime, st.ctime, since)
}

func stampedSince(mtime, ctime int64, since time.Time) bool {
	slack := clockSlack
	if mtime%int64(time.Second) == 0 && ctime%int64(time.Second) == 0 {
		slack = coarseStep
	}
	return max(mtime, ctime) >= since.Add(-slack).UnixNano()
}
