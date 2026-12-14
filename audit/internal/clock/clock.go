// Package clock is the time port of the audit packages: a Clock reads the wall clock, and the zero value is the system clock.
package clock

import (
	"context"
	"time"
)

// Clock returns the current time; nil means the system clock.
type Clock func() time.Time

// Now returns the current time.
func (c Clock) Now() time.Time {
	if c == nil {
		return time.Now()
	}
	return c()
}

// Since returns the time elapsed since t.
func (c Clock) Since(t time.Time) time.Duration {
	return c.Now().Sub(t)
}

type key struct{}

// With returns a context that carries c.
func With(ctx context.Context, c Clock) context.Context {
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, c)
}

// From returns the clock carried by ctx, or the system clock.
func From(ctx context.Context) Clock {
	c, _ := ctx.Value(key{}).(Clock)
	return c
}
