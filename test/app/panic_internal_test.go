package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/recovery"
)

func runWithSeam(t *testing.T, seam func(ctx context.Context, args []string), args ...string) (int, string) {
	t.Helper()
	testSeam = seam
	t.Cleanup(func() { testSeam = nil })
	var out, errs strings.Builder
	code := Test(t.Context(), t.TempDir(), append([]string{"-all", "x"}, args...), &out, &errs)
	return code, errs.String()
}

func TestAPanicInAWorkerGoroutineIsAnErrorAndNotACrash(t *testing.T) {
	code, errs := runWithSeam(t, func(ctx context.Context, _ []string) {
		recovery.Go(ctx, func() { panic("injected in a worker") })
		<-ctx.Done()
	})
	if code != PanicExit || !strings.Contains(errs, "injected in a worker") {
		t.Fatalf("code %d, stderr %q: want %d and the panic named", code, errs, PanicExit)
	}
}

func TestAPanicInTheCallingGoroutineIsAnErrorAndNotACrash(t *testing.T) {
	code, errs := runWithSeam(t, func(context.Context, []string) { panic("injected in the caller") })
	if code != PanicExit || !strings.Contains(errs, "injected in the caller") {
		t.Fatalf("code %d, stderr %q: want %d and the panic named", code, errs, PanicExit)
	}
}

func TestAPanicOfOneCallIsNotReportedByAConcurrentCall(t *testing.T) {
	panicked := make(chan struct{})
	testSeam = func(ctx context.Context, args []string) {
		if slices.Contains(args, "PANIC") {
			recovery.Go(ctx, func() { panic("only this call") })
			<-ctx.Done()
			close(panicked)
			return
		}
		<-panicked
	}
	t.Cleanup(func() { testSeam = nil })
	type result struct {
		code int
		errs string
	}
	run := func(args ...string) <-chan result {
		ch := make(chan result, 1)
		go func() {
			var out, errs strings.Builder
			code := Test(t.Context(), t.TempDir(), args, &out, &errs)
			ch <- result{code, errs.String()}
		}()
		return ch
	}
	bad, good := run("-h", "PANIC"), run("-h")
	if r := <-bad; r.code != PanicExit || !strings.Contains(r.errs, "only this call") {
		t.Fatalf("the panicking call got %+v", r)
	}
	if r := <-good; r.code != 0 || strings.Contains(r.errs, "only this call") {
		t.Fatalf("the other call got %+v, want exit 0 and no foreign panic", r)
	}
}
