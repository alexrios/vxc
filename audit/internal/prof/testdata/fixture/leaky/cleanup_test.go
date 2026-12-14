package leaky

import "testing"

func TestCleanupStopsWorker(t *testing.T) {
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() { <-stop }()
}

func TestSubtestsShareParentWorker(t *testing.T) {
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			go func() { <-stop }()
		})
	}
}
