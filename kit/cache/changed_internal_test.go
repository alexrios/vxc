package cache

import (
	"testing"
	"time"
)

func TestStampedSinceAllowsForTheStepOfTheFileSystem(t *testing.T) {
	since := time.Unix(1000, 500_000_000)
	at := func(sec, ms int64) int64 { return sec*int64(time.Second) + ms*int64(time.Millisecond) }
	for _, c := range []struct {
		name         string
		mtime, ctime int64
		want         bool
	}{
		{"later", at(1000, 600), at(1000, 600), true},
		{"a tick before, as the kernel stamps", at(1000, 490), at(1000, 490), true},
		{"well before", at(1000, 400), at(1000, 400), false},
		{"an old time kept by a rename", at(10, 0), at(1000, 600), true},
		{"whole seconds, cut down to before", at(1000, 0), at(1000, 0), true},
		{"even seconds, cut down to before", at(999, 0), at(999, 0), true},
		{"whole seconds, well before", at(998, 0), at(998, 0), false},
		{"a time set to a whole second, changed before", at(1000, 0), at(999, 900), false},
	} {
		if got := stampedSince(c.mtime, c.ctime, since); got != c.want {
			t.Errorf("%s: got %t, want %t", c.name, got, c.want)
		}
	}
}
