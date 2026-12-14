package leaky

import "testing"

func TestTable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		leak   bool
		retain bool
	}{
		{"case_0", false, false},
		{"case_1", true, false},
		{"case_2", false, false},
		{"case_3", false, true},
		{"case_4", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.leak {
				ch := make(chan struct{})
				go func() { <-ch }()
			}
			if tc.retain {
				Retain(1 << 20)
			}
		})
	}
}
