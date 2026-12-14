package findings_test

import (
	"os"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

func TestMain(m *testing.M) {
	os.Exit(oracletest.RunPinned(m))
}
