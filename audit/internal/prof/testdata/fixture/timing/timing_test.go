package timing

import (
	"testing"
	"time"
)

var sink []byte

func TestWaitsOnTimer(t *testing.T) {
	done := make(chan struct{})
	timer := time.AfterFunc(time.Microsecond, func() { close(done) })
	<-done
	timer.Stop()
}

func TestPlain(t *testing.T) {
	sink = make([]byte, 100)
}

func TestPlain1(t *testing.T) {
	sink = make([]byte, 100)
}

func TestPlain2(t *testing.T) {
	sink = make([]byte, 200)
}

func TestPlain3(t *testing.T) {
	sink = make([]byte, 300)
}

func TestPlain4(t *testing.T) {
	sink = make([]byte, 400)
}

func TestPlain5(t *testing.T) {
	sink = make([]byte, 500)
}

func TestPlain6(t *testing.T) {
	sink = make([]byte, 600)
}

func TestPlain7(t *testing.T) {
	sink = make([]byte, 700)
}

func TestPlain8(t *testing.T) {
	sink = make([]byte, 800)
}
