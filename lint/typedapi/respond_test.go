package typedapi_test

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestRespondCancelsTheRunWhenTheAskerGoes(t *testing.T) {
	old := typedapi.HeartbeatInterval
	typedapi.HeartbeatInterval = 20 * time.Millisecond
	t.Cleanup(func() { typedapi.HeartbeatInterval = old })

	client, server := net.Pipe()
	cancelled := make(chan struct{})
	go func() {
		_, _ = typedapi.RespondContext(context.Background(), server, server, func(ctx context.Context, _ typedapi.Request) (typedapi.Outcome, error) {
			<-ctx.Done()
			close(cancelled)
			return typedapi.Outcome{}, ctx.Err()
		})
	}()
	if err := json.NewEncoder(client).Encode(typedapi.Request{}); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the run kept going after the asker went away")
	}
}

func lateExportsOf(t *testing.T, wait time.Duration, send func(w net.Conn)) map[string]string {
	t.Helper()
	client, server := net.Pipe()
	got := make(chan map[string]string, 1)
	go func() {
		_, _ = typedapi.RespondContext(context.Background(), server, server, func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
			if r.LateExports() != nil {
				t.Error("the exports were known before the asker sent them")
			}
			for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
				if m := r.LateExports(); m != nil {
					got <- m
					return typedapi.Outcome{}, nil
				}
			}
			got <- nil
			return typedapi.Outcome{}, nil
		})
	}()
	go func() {
		dec := json.NewDecoder(client)
		for dec.More() {
			var rep typedapi.Reply
			if dec.Decode(&rep) != nil {
				return
			}
		}
	}()
	if err := json.NewEncoder(client).Encode(typedapi.Request{ExportsLate: true}); err != nil {
		t.Fatal(err)
	}
	send(client)
	select {
	case m := <-got:
		return m
	case <-time.After(10 * time.Second):
		t.Fatal("the run never finished")
		return nil
	}
}

func TestRespondHandsTheRunTheExportsThatArriveAfterTheRequest(t *testing.T) {
	m := lateExportsOf(t, 5*time.Second, func(w net.Conn) {
		time.Sleep(50 * time.Millisecond)
		if err := typedapi.SendExports(w, map[string]string{"fmt": "/cache/fmt.a"}); err != nil {
			t.Error(err)
		}
		_ = w.Close()
	})
	if m["fmt"] != "/cache/fmt.a" || len(m) != 1 {
		t.Fatalf("got %v", m)
	}
}

func TestRespondHandsTheRunNoExportsWhenTheAskerClosesFirst(t *testing.T) {
	if m := lateExportsOf(t, 300*time.Millisecond, func(w net.Conn) { _ = w.Close() }); len(m) != 0 {
		t.Fatalf("got %v", m)
	}
}
