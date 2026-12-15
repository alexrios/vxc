package report

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func sameDecoding(t *testing.T, data []byte) {
	t.Helper()
	var got, want Report
	err, stdErr := unmarshal(data, &got), json.Unmarshal(data, &want)
	if fmt.Sprint(err) != fmt.Sprint(stdErr) {
		t.Fatalf("error %v, want %v\n%s", err, stdErr, data)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded\n %+v\nwant\n %+v\n%s", got, want, data)
	}
}

func TestUnmarshalEqualsTheStandardDecoder(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	edits := []string{"", "null", "0", "-0", "01", "-1", "1e2", "1.5", "9223372036854775807", "99999999999999999999", "true", "[]", "{}", "{", "}", "[", "]", ",", ":", "\"", "\\", "\\u00e9", "\\ud800", "\\/", "\n", "\x01", "\xff", "é", " ", "\"line\":3,", "\"Line\":3,", "\"nope\":{\"a\":[1]},"}
	direct := 0
	for round := range 1500 {
		var rep Report
		encodeFiller{r, 0.3 + 0.7*r.Float64()}.set(reflect.ValueOf(&rep).Elem(), 0)
		data, err := json.Marshal(rep)
		if round%2 == 0 {
			data, err = json.MarshalIndent(rep, "", "  ")
		}
		if err != nil {
			t.Fatal(err)
		}
		sameDecoding(t, data)
		d := &decoder{s: string(data)}
		var fresh Report
		if d.value(planOf(reflect.TypeFor[Report]()), reflect.ValueOf(&fresh).Elem()) && d.end() {
			direct++
		}
		for range 8 {
			at := r.IntN(len(data) + 1)
			cut := min(at+r.IntN(6), len(data))
			sameDecoding(t, []byte(string(data[:at])+edits[r.IntN(len(edits))]+string(data[cut:])))
		}
	}
	if direct < 1200 {
		t.Fatalf("the direct path decoded %d of 1500 documents", direct)
	}
}

func TestUnmarshalReadsRecordedReportsAsTheStandardDecoder(t *testing.T) {
	for _, pattern := range []string{"../cmd/vxaudit/testdata/compare/*.json", "../internal/mcp/testdata/*.json"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v, no file", pattern, err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			sameDecoding(t, data)
		}
	}
}

func TestUnmarshalKeepsEveryElementOfALongList(t *testing.T) {
	var rep Report
	rep.Mutation = &Mutation{}
	for i := range 3000 {
		rep.Mutation.Mutants = append(rep.Mutation.Mutants, Mutant{ID: i, Reason: strings.Repeat("x", i%97)})
	}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	sameDecoding(t, data)
}
