package optionparity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Fields of a result the gate compares, each waived on its own by a known.txt scope: vxlint's exit code, stdout and
// stderr, vxfmt's files, stderr and exit code, and whether vxlint started golangci-lint.
const (
	FieldExit      = "exit"
	FieldStdout    = "stdout"
	FieldStderr    = "stderr"
	FieldFmt       = "fmt"
	FieldFmtStderr = "fmt-stderr"
	FieldFmtExit   = "fmt-exit"
	FieldDelegated = "delegated"
)

// Difference is one field of one side of a recording where vxlint differs from golangci-lint, with the bytes vxlint
// printed there.
type Difference struct {
	Side, Field, Got, Text string
}

// Key is the side and field, as a known.txt scope names them.
func (d Difference) Key() string { return d.Side + "/" + d.Field }

// Pin is what a known.txt scope pins the field to: vxlint's exit code, or a hash of the bytes vxlint printed; whether
// vxlint started golangci-lint is not pinned.
func (d Difference) Pin() string {
	switch d.Field {
	case FieldExit, FieldFmtExit:
		return d.Got
	case FieldDelegated:
		return ""
	}
	h := sha256.Sum256([]byte(d.Got))
	return "sha256:" + hex.EncodeToString(h[:6])
}

// Differences lists the fields where got differs from want on side, in a fixed order.
func Differences(side string, want, got Result) []Difference {
	var out []Difference
	add := func(field, w, g string) {
		if w != g {
			out = append(out, Difference{Side: side, Field: field, Got: g, Text: fmt.Sprintf("%s %s:\n--- golangci-lint\n%s\n--- vxlint\n%s", side, field, w, g)})
		}
	}
	add(FieldExit, strconv.Itoa(want.Exit), strconv.Itoa(got.Exit))
	add(FieldStdout, want.Stdout, got.Stdout)
	add(FieldStderr, want.Stderr, got.Stderr)
	add(FieldFmt, joinFmt(want.Fmt), joinFmt(got.Fmt))
	add(FieldFmtStderr, want.FmtStderr, got.FmtStderr)
	return out
}

func joinFmt(m map[string]string) string {
	var b strings.Builder
	for _, f := range slices.Sorted(maps.Keys(m)) {
		fmt.Fprintf(&b, "%s\n%s", f, m[f])
	}
	return b.String()
}

// Waiver is one line of known.txt: a recording vxlint does not match yet, the fields it differs in, each pinned to what
// vxlint prints there when that can be pinned, and the issue that owns it.
type Waiver struct {
	Linter, Scenario string
	Scope            map[string]string
	Reason           string
}

var scopeItem = regexp.MustCompile(`^@(recorded|base|defaults)/(exit|stdout|stderr|fmt|fmt-stderr|fmt-exit|delegated)(=\S+)?$`)

// ReadWaivers reads known.txt: lines of "linter scenario scope #issue: reason", where scope is a comma-separated list
// of side/field[=pin]; blank lines and lines starting with # are skipped.
func ReadWaivers(path string) ([]Waiver, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	var out []Waiver
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.SplitN(line, " ", 4)
		if len(f) < 4 || !strings.HasPrefix(f[3], "#") {
			return nil, fmt.Errorf("%s:%d: want linter, scenario, scope and #issue: reason", path, i+1)
		}
		w := Waiver{Linter: f[0], Scenario: f[1], Scope: map[string]string{}, Reason: f[3]}
		for item := range strings.SplitSeq(f[2], ",") {
			if !scopeItem.MatchString(item) {
				return nil, fmt.Errorf("%s:%d: %q is not @recorded, @base or @defaults, a slash and a field (%s), with an optional =pin", path, i+1, item, strings.Join(fields, ", "))
			}
			key, pin, _ := strings.Cut(item, "=")
			if _, dup := w.Scope[key]; dup {
				return nil, fmt.Errorf("%s:%d: %s twice", path, i+1, key)
			}
			w.Scope[key] = pin
		}
		out = append(out, w)
	}
	return out, nil
}

var fields = []string{FieldExit, FieldStdout, FieldStderr, FieldFmt, FieldFmtStderr, FieldFmtExit, FieldDelegated}

// Judge lists what is wrong with a recording's differences under its waiver, nil when there is none: a difference the
// waiver does not name, a field whose bytes are not the ones it pins, and a field it names that no longer differs.
func Judge(diffs []Difference, w *Waiver) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range diffs {
		seen[d.Key()] = true
		pin, waived := "", false
		if w != nil {
			pin, waived = w.Scope[d.Key()]
		}
		switch {
		case !waived:
			out = append(out, "vxlint differs from golangci-lint in "+d.Key()+", which known.txt does not waive:\n"+d.Text)
		case pin != "" && pin != d.Pin():
			out = append(out, fmt.Sprintf("%s differs otherwise than known.txt pins (%s, now %s):\n%s", d.Key(), pin, d.Pin(), d.Text))
		}
	}
	if w != nil {
		for _, key := range slices.Sorted(maps.Keys(w.Scope)) {
			if !seen[key] {
				out = append(out, key+" now matches golangci-lint: delete it from the line's scope in known.txt ("+w.Reason+")")
			}
		}
	}
	return out
}
