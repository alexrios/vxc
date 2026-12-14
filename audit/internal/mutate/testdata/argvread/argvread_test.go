package argvread

import "testing"

func TestExecute(t *testing.T) {
	if err := Execute(); err != nil {
		t.Fatal(err)
	}
}
