package cache

import (
	"context"
	"time"

	"example.org/partial/dep"
)

var header string = dep.EscapingKey + "=" + dep.AllowUTF8
var localHeader string = "escaping" + "=" + "allow-utf-8"

type entry struct{ mod time.Time }

var cache dep.AtomicValue[entry]

func same(prev, cur entry) bool {
	if c, ok := cache.LoadOk(); ok && c.mod == cur.mod {
		return true
	}
	return prev.mod == cur.mod
}

func withKey(ctx context.Context) context.Context {
	return context.WithValue(ctx, dep.EscapingKey, header)
}
