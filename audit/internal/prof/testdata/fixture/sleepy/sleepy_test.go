package sleepy

import (
	"testing"
	"time"
)

func TestNap(t *testing.T) { time.Sleep(120 * time.Millisecond) }

func TestShortNap(t *testing.T) { time.Sleep(40 * time.Millisecond) }
