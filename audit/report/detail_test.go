package report

import (
	"bytes"
	"testing"
)

func TestParseDetail(t *testing.T) {
	for in, want := range map[string]string{"": DetailNormal, "normal": DetailNormal, "summary": DetailSummary, "full": DetailFull} {
		got, err := ParseDetail(in)
		if err != nil || got != want {
			t.Errorf("ParseDetail(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseDetail("verbose"); err == nil {
		t.Errorf("ParseDetail(verbose) accepted an unknown level")
	}
}

func TestApplySummaryKeepsCountsOnly(t *testing.T) {
	r := fixture()
	view := RenderOptions{Detail: DetailSummary}.Apply(r)
	if len(view.Findings) != 0 || len(view.Mutation.Mutants) != 0 || len(view.Mutation.Candidates) != 0 {
		t.Errorf("summary kept lists: findings=%d mutants=%d candidates=%d", len(view.Findings), len(view.Mutation.Mutants), len(view.Mutation.Candidates))
	}
	if view.Summary != r.Summary {
		t.Errorf("summary changed: %+v vs %+v", view.Summary, r.Summary)
	}
	if len(r.Findings) != 2 || len(r.Mutation.Mutants) != 2 {
		t.Errorf("Apply changed the original report")
	}
}

func TestApplyNormalAndFullAreIdentity(t *testing.T) {
	r := fixture()
	for _, d := range []string{DetailNormal, DetailFull} {
		if got := (RenderOptions{Detail: d}).Apply(r); got != r {
			t.Errorf("Apply(%s) returned a copy", d)
		}
	}
}

func TestWriteQuiet(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteQuiet(&buf, fixture()); err != nil {
		t.Fatalf("WriteQuiet: %v", err)
	}
	if got, want := buf.String(), "score 50.0% killed 1/2 survived 1\n"; got != want {
		t.Errorf("quiet = %q, want %q", got, want)
	}
}

func TestWriteQuietWithoutMutation(t *testing.T) {
	r := fixture()
	r.Mutation = nil
	r.Summarize()
	var buf bytes.Buffer
	if err := WriteQuiet(&buf, r); err != nil {
		t.Fatalf("WriteQuiet: %v", err)
	}
	if got, want := buf.String(), "score n/a killed 0/0 survived 0\n"; got != want {
		t.Errorf("quiet = %q, want %q", got, want)
	}
}
