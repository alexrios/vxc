package procvary

import (
	"os"
	"strconv"
	"testing"
)

var size = 1 << 10

func init() {
	mark := os.Getenv("VXFIX_MARK")
	if mark == "" || os.Getenv("VXPROF_STABLE") == "" {
		return
	}
	for n := 0; ; n++ {
		f, err := os.OpenFile(mark+strconv.Itoa(n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			size = 1 << 16
			return
		}
		f.Close()
		size = 1 << (10 + n)
		return
	}
}

var sink []byte

func TestSizeDependsOnProcess(t *testing.T) {
	sink = make([]byte, size)
}

func TestSizeFixed(t *testing.T) {
	sink = make([]byte, 2048)
}
