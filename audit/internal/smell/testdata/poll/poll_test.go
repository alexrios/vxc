package poll

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatPostSleep(t *testing.T) {
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat("mark"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never started")
		}
	}
}

func TestGlobCondLoop(t *testing.T) {
	var slow string
	for deadline := time.Now().Add(10 * time.Second); slow == "" && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		matches, _ := filepath.Glob("*.json")
		if len(matches) == 1 {
			slow = matches[0]
		}
	}
	if slow == "" {
		t.Fatal("no report")
	}
}

func TestReadFileBodySleep(t *testing.T) {
	deadline := time.Now().Add(10 * time.Second)
	for {
		if raw, err := os.ReadFile("pid"); err == nil && len(raw) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no pid")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestUntilPoll(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	for time.Until(deadline) > 0 {
		if _, err := os.Stat("mark"); err == nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("never")
}

func TestPureWaitWithDeadline(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	t.Error("x")
}

func TestUnboundedPoll(t *testing.T) {
	for {
		if _, err := os.Stat("mark"); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	t.Error("x")
}

func TestLoopWithoutDeadline(t *testing.T) {
	for i := 0; i < 3; i++ {
		time.Sleep(time.Millisecond)
	}
	t.Error("x")
}

func TestSleepInClosureOfPoll(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("mark"); err == nil {
			break
		}
		func() { time.Sleep(time.Millisecond) }()
	}
	t.Error("x")
}

func TestSleepAfterPollLoop(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("mark"); err == nil {
			break
		}
	}
	time.Sleep(time.Millisecond)
	t.Error("x")
}
