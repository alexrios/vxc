package hang

import (
	"testing"
	"time"
)

func TestQuick(t *testing.T) {}

func TestStuck(t *testing.T) { time.Sleep(time.Minute) }

func TestNeverStarted(t *testing.T) {}
