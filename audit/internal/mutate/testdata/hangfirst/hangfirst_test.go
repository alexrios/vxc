package hangfirst

import "testing"

func TestVolatileHangsOnAnyChange(t *testing.T) {
	done := make(chan struct{})
	go func() { close(done) }()
	<-done
	if Write() != 1 {
		select {}
	}
}

func TestSteadyFailsOnAnyChange(t *testing.T) {
	if Write() != 1 {
		t.Fatal("Write")
	}
}
