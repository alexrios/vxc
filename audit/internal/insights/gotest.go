package insights

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"regexp"
	"strings"
)

// Key names one top-level test of one package.
type Key struct {
	Package string
	Name    string
}

// Counts is how often one top-level test passed and failed in a go test -json stream, and its slowest elapsed time.
type Counts struct {
	Pass      int
	Fail      int
	ElapsedMS int64
}

// Outcome is flaky when the same stream both passed and failed the test, fail when it only failed, else pass.
func (c Counts) Outcome() string {
	switch {
	case c.Fail > 0 && c.Pass > 0:
		return Flaky
	case c.Fail > 0:
		return Fail
	default:
		return Pass
	}
}

type goEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
}

// ParseGoTestJSON counts the pass and fail events of each top-level test in a go test -json stream; subtests are skipped.
func ParseGoTestJSON(r io.Reader) (map[Key]Counts, error) {
	out := map[Key]Counts{}
	dec := json.NewDecoder(r)
	for {
		var ev goEvent
		err := dec.Decode(&ev)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("go test json: %w", err)
		}
		if ev.Test == "" || strings.Contains(ev.Test, "/") || (ev.Action != Pass && ev.Action != Fail) {
			continue
		}
		k := Key{ev.Package, ev.Test}
		c := out[k]
		if ev.Action == Pass {
			c.Pass++
		} else {
			c.Fail++
		}
		c.ElapsedMS = max(c.ElapsedMS, int64(math.Round(ev.Elapsed*1000)))
		out[k] = c
	}
}

// NewTest is a test function added by a diff, with the package directory it lives in as a go test path.
type NewTest struct {
	Dir  string
	Name string
}

var testFuncRe = regexp.MustCompile(`^func (Test[A-Za-z0-9_]*)\(`)

// NewTests reads a unified diff made with --relative and returns the Test functions it adds.
func NewTests(diff string) []NewTest {
	var out []NewTest
	dir := ""
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "+++ "):
			dir = dirOf(strings.TrimPrefix(line, "+++ "))
		case strings.HasPrefix(line, "+func "):
			if m := testFuncRe.FindStringSubmatch(line[1:]); m != nil && dir != "" {
				out = append(out, NewTest{Dir: dir, Name: m[1]})
			}
		}
	}
	return out
}

func dirOf(file string) string {
	file = strings.TrimPrefix(file, "b/")
	if file == "/dev/null" {
		return ""
	}
	return "./" + path.Dir(file)
}

// ReadGoTestJSON opens a go test -json file and counts its tests.
func ReadGoTestJSON(file string) (map[Key]Counts, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("open go test json: %w", err)
	}
	defer f.Close()
	return ParseGoTestJSON(f)
}
