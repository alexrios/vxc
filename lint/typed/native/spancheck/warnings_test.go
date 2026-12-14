package spancheck

import (
	"bytes"
	"log"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestStartSpanSignatureWarnings(t *testing.T) {
	cases := map[string]struct {
		sig  string
		want string
	}{
		"invalid signature": {
			sig:  "no-separator",
			want: "spancheck: invalid start span signature \"no-separator\". expected regex:telemetry-type\n",
		},
		"empty pattern": {
			sig:  ":opentelemetry",
			want: "spancheck: invalid start span signature, empty pattern\n",
		},
		"bad regex": {
			sig:  "(:opentelemetry",
			want: "spancheck: failed to compile regex from signature (: error parsing regexp: missing closing ): `(`\n",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			cfg := &checkConfig{warnings: &buf, startSpanMatchersSlice: []string{tc.sig}}

			cfg.parseStartSpanSignatures()

			if got := buf.String(); got != tc.want {
				t.Fatalf("warning = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStartSpanUnknownTypeWarning(t *testing.T) {
	var buf bytes.Buffer
	cfg := &checkConfig{warnings: &buf, startSpanMatchersSlice: []string{"foo:nosuchtype"}}

	cfg.parseStartSpanSignatures()

	got := buf.String()
	const prefix = "spancheck: invalid start span type \"nosuchtype\". expected one of "
	if !strings.HasPrefix(got, prefix) || !strings.HasSuffix(got, "\n") {
		t.Fatalf("warning = %q, want prefix %q and a trailing newline", got, prefix)
	}

	listed := strings.Split(strings.TrimSuffix(strings.TrimPrefix(got, prefix), "\n"), ", ")
	var want []string
	for k := range spanTypes() {
		want = append(want, k)
	}
	slices.Sort(listed)
	slices.Sort(want)
	if !slices.Equal(listed, want) {
		t.Fatalf("listed span types = %v, want %v", listed, want)
	}
}

func TestIgnoreSignatureFlagRegexWarning(t *testing.T) {
	var buf bytes.Buffer

	cfg := &checkConfig{warnings: &buf}
	if got := cfg.createRegex([]string{"("}); got != nil {
		t.Fatalf("createRegex returned %v, want nil", got)
	}

	want := "spancheck: failed to compile regex from signature flag regex=(() err=error parsing regexp: missing closing ): `(()`\n"
	if got := buf.String(); got != want {
		t.Fatalf("warning = %q, want %q", got, want)
	}
}

func TestGolangciLogWritesUpstreamWarnFormat(t *testing.T) {
	var buf bytes.Buffer
	flags, out := log.Flags(), log.Writer()
	log.SetFlags(0)
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetFlags(flags); log.SetOutput(out) })

	a, err := ConfigureGolangci(map[string]any{"extra-start-span-signatures": []any{""}})
	if err != nil {
		t.Fatal(err)
	}
	analysistest.Run(t, analysistest.TestData(), a, "base")

	const want = "[WARN] invalid start span signature \"\". expected regex:telemetry-type\n"
	if got := buf.String(); got != want {
		t.Fatalf("warning = %q, want %q", got, want)
	}
}
