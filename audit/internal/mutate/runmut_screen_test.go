package mutate

import "testing"

func TestAScreenOfUnsafeTasksDoesNothingWhenRunsAreSerial(t *testing.T) {
	p := &pkgRun{opts: Options{Jobs: 1, Selection: "cover"}, mod: &modRun{unsafe: map[testID]bool{{Name: "A"}: true}}}
	got := p.screenUnsafe(t.Context(), []task{{tests: []testID{{Name: "A"}, {Name: "B"}}}})
	if len(got) != 1 || got[0] != nil {
		t.Fatalf("screen = %v", got)
	}
}
