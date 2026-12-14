package structtag

import (
	"errors"
	"testing"
)

func TestParseOfOnlySpacesReportsNoTags(t *testing.T) {
	t.Parallel()
	for _, tag := range []string{" ", "   "} {
		tags, err := Parse(tag)
		if !errors.Is(err, ErrNoTags) || tags != nil {
			t.Errorf("Parse(%q) = %v, %v; want nil, ErrNoTags", tag, tags, err)
		}
	}
}

func TestParseKeepsThePairsInOrder(t *testing.T) {
	t.Parallel()
	tags, err := Parse(`json:"a" xml:"b"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := tags.String(); got != `json:"a" xml:"b"` || tags.Len() != 2 {
		t.Errorf("Parse = %q with %d tags", got, tags.Len())
	}
}
