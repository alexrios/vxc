package tinyshare

import (
	"runtime"
	"testing"
	"time"
)

var churn, sink []byte

func init() {
	go func() {
		for {
			churn = make([]byte, int(time.Now().UnixNano()>>3)%15+1)
			time.Sleep(15 * time.Microsecond)
		}
	}()
}

func take() {
	runtime.KeepAlive(sink)
	sink = make([]byte, 8)
}

func TestOne(t *testing.T)   { take() }
func TestTwo(t *testing.T)   { take() }
func TestThree(t *testing.T) { take() }
func TestFour(t *testing.T)  { take() }
func TestFive(t *testing.T)  { take() }
func TestSix(t *testing.T)   { take() }
func TestSeven(t *testing.T) { take() }
func TestEight(t *testing.T) { take() }
