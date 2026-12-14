package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

type markHost struct{ typedapi.Host }

func (markHost) Run(context.Context, typedapi.Request) (typedapi.Outcome, error) {
	return typedapi.Outcome{CacheErr: "in process"}, nil
}

func daemonSocket(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	sock, err := socketPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(sock) })
	return sock
}

func answerFrom(t *testing.T, sock, mark string) {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = typedapi.RespondContext(context.Background(), c, c, func(context.Context, typedapi.Request) (typedapi.Outcome, error) {
				return typedapi.Outcome{CacheErr: mark}, nil
			})
			_ = c.Close()
		}
	}()
}

func TestWorkerUsesARunningDaemonAndNeverStartsOne(t *testing.T) {
	sock := daemonSocket(t)
	tool := Tool{Host: markHost{}}
	o, err := tool.runPreferringDaemon(t.Context(), typedapi.Request{})
	if err != nil || o.CacheErr != "in process" {
		t.Fatalf("no daemon: %+v %v; want the request run in this process", o, err)
	}
	if _, err := os.Stat(sock); err == nil {
		t.Fatal("the worker started a daemon")
	}
	answerFrom(t, sock, "daemon")
	o, err = tool.runPreferringDaemon(t.Context(), typedapi.Request{})
	if err != nil || o.CacheErr != "daemon" {
		t.Fatalf("daemon running: %+v %v; want the daemon to answer", o, err)
	}
}

func TestWorkerFallsBackFromADeadDaemon(t *testing.T) {
	sock := daemonSocket(t)
	ln, err := new(net.ListenConfig).Listen(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = ln.Close()
	t.Cleanup(func() { _ = os.Remove(sock) })
	o, err := Tool{Host: markHost{}}.runPreferringDaemon(t.Context(), typedapi.Request{})
	if err != nil || o.CacheErr != "in process" {
		t.Fatalf("stale socket: %+v %v; want the request run in this process", o, err)
	}
}

func TestWorkerFallsBackFromADaemonThatDiesOrNeverAnswers(t *testing.T) {
	old := daemonIdleTimeout
	daemonIdleTimeout = 200 * time.Millisecond
	t.Cleanup(func() { daemonIdleTimeout = old })
	sock := daemonSocket(t)
	ln, err := new(net.ListenConfig).Listen(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	held := make(chan net.Conn, 4)
	accepting := make(chan struct{})
	t.Cleanup(func() {
		_ = ln.Close()
		<-accepting
		close(held)
		for c := range held {
			_ = c.Close()
		}
	})
	go func() {
		defer close(accepting)
		for n := 0; ; n++ {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if n == 0 {
				_ = c.Close()
				continue
			}
			held <- c
		}
	}()
	for _, name := range []string{"dies after accepting", "never answers"} {
		done := make(chan typedapi.Outcome, 1)
		go func() {
			o, _ := Tool{Host: markHost{}}.runPreferringDaemon(t.Context(), typedapi.Request{})
			done <- o
		}()
		select {
		case o := <-done:
			if o.CacheErr != "in process" {
				t.Fatalf("%s: %+v; want the request run in this process", name, o)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the worker hung", name)
		}
	}
}
