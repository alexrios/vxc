package prof

import "testing"

func TestVariableIsAnySignalThatTheAllocationMoves(t *testing.T) {
	for _, c := range []struct {
		name string
		t    TestProfile
		want bool
	}{
		{"steady", TestProfile{}, false},
		{"exact runs disagree", TestProfile{AllocVaries: true}, true},
		{"stable processes disagree", TestProfile{AllocStableVaries: true}, true},
		{"both", TestProfile{AllocVaries: true, AllocStableVaries: true}, true},
	} {
		if got := c.t.varies(); got != c.want {
			t.Errorf("%s: varies = %v, want %v", c.name, got, c.want)
		}
	}
}
