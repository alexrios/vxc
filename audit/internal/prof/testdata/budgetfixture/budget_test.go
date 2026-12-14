package budgetfixture

import (
	"testing"
	"time"
)

var sink []byte

func TestBurnsAllocationForTwoSeconds(t *testing.T) {
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		sink = make([]byte, 64)
	}
}
