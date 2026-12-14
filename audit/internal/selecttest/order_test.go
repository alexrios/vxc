package selecttest

import "testing"

func TestOrderRunsBothToolsAndVariesFirstWhenShuffled(t *testing.T) {
	first := map[string]int{}
	for range 200 {
		var got []string
		steps := order(true, func() { got = append(got, "full") }, func() { got = append(got, "ci") })
		for _, s := range steps {
			s()
		}
		if len(got) != 2 {
			t.Fatalf("steps = %v, want both", got)
		}
		first[got[0]]++
	}
	if first["full"] == 0 || first["ci"] == 0 {
		t.Errorf("first runner counts = %v, want both tools to go first sometimes", first)
	}
}

func TestOrderKeepsFullFirstWhenNotShuffled(t *testing.T) {
	var got []string
	for _, s := range order(false, func() { got = append(got, "full") }, func() { got = append(got, "ci") }) {
		s()
	}
	if got[0] != "full" {
		t.Errorf("order = %v, want full first", got)
	}
}
