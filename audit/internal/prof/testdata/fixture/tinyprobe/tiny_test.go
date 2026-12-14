package tinyprobe

import (
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"testing"
)

func record(name string) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s := []metrics.Sample{{Name: "/gc/heap/tiny/allocs:objects"}}
	metrics.Read(s)
	f, err := os.OpenFile(os.Getenv("TINY_OUT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	f.WriteString(name + " " + strconv.FormatUint(s[0].Value.Uint64(), 10) + "\n")
	f.Close()
}

func TestOne(t *testing.T)   { record("one") }
func TestTwo(t *testing.T)   { record("two") }
func TestThree(t *testing.T) { record("three") }
func TestFour(t *testing.T)  { record("four") }
