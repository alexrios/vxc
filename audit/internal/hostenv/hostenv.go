// Package hostenv is the environment port of the audit packages: the zero value reads the process environment.
package hostenv

import (
	"context"
	"os"
)

// Env reads the process environment; a nil field falls back to the os package.
type Env struct {
	Environ func() []string
	Getenv  func(string) string
}

// List returns the environment as KEY=value pairs.
func (e Env) List() []string {
	if e.Environ == nil {
		return os.Environ()
	}
	return e.Environ()
}

// Get returns the value of the variable key.
func (e Env) Get(key string) string {
	if e.Getenv == nil {
		return os.Getenv(key)
	}
	return e.Getenv(key)
}

type ctxKey struct{}

// With returns a context that carries e.
func With(ctx context.Context, e Env) context.Context {
	if e.Environ == nil && e.Getenv == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, e)
}

// From returns the environment carried by ctx, or the process environment.
func From(ctx context.Context) Env {
	e, _ := ctx.Value(ctxKey{}).(Env)
	return e
}
