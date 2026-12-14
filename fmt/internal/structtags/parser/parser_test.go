package parser_test

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/internal/structtags/parser"
)

type pair struct{ key, value string }

type pairs struct{ got []pair }

func (p *pairs) Fill(key, value string) error {
	p.got = append(p.got, pair{key, value})
	return nil
}

func (p *pairs) Data() []pair { return p.got }

var (
	keyRunes   = []rune("abcxyzABC019_-./!é日")
	valueRunes = []rune("abc ,:\"\\\t\n'`é日\x00\x7f")
	fragments  = []string{"k", "json", ":", `"`, `\`, `\"`, "v", " ", "  ", "\t", `\x41`, `\q`, `\u00e9`, `\xff`, "\x7f", "é", ",", "''"}
)

func randomString(r *rand.Rand, runes []rune, n int) string {
	var b strings.Builder
	for range n {
		b.WriteRune(runes[r.IntN(len(runes))])
	}
	return b.String()
}

func TestTagReadsBackEveryPairItWasBuiltFrom(t *testing.T) {
	r := rand.New(rand.NewPCG(1381, 2))
	for range 5000 {
		var want []pair
		var parts []string
		for range 1 + r.IntN(4) {
			p := pair{randomString(r, keyRunes, 1+r.IntN(6)), randomString(r, valueRunes, r.IntN(8))}
			if strings.ContainsFunc(p.key, func(c rune) bool { return c <= ' ' || c == ':' || c == '"' || c == 0x7f }) {
				continue
			}
			want = append(want, p)
			parts = append(parts, p.key+":"+strconv.Quote(p.value))
		}
		tag := strings.Repeat(" ", r.IntN(2)) + strings.Join(parts, strings.Repeat(" ", 1+r.IntN(2))) + strings.Repeat(" ", r.IntN(2))
		got, err := parser.Tag(tag, &pairs{})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Tag(%q) = %q, %v; want %q", tag, got, err, want)
		}
	}
}

func TestTagAgreesWithReflectLookup(t *testing.T) {
	r := rand.New(rand.NewPCG(1381, 3))
	for range 20000 {
		var b strings.Builder
		for range r.IntN(10) {
			b.WriteString(fragments[r.IntN(len(fragments))])
		}
		agreesWithLookup(t, b.String())
	}
}

func FuzzTagAgreesWithReflectLookup(f *testing.F) {
	for _, s := range []string{`json:"a" yaml:"b"`, `a:"\q"`, `a:"x"b:"y"`, ` k:"v" `, `k:`, "k:\"\x7f\"", `:"v"`} {
		f.Add(s)
	}
	f.Fuzz(agreesWithLookup)
}

func agreesWithLookup(t *testing.T, tag string) {
	t.Helper()
	got, err := parser.Tag(tag, &pairs{})
	if err != nil {
		if !errors.Is(err, parser.ErrSyntax) && !errors.Is(err, strconv.ErrSyntax) {
			t.Fatalf("Tag(%q): %v; want ErrSyntax or an unquote error", tag, err)
		}
		return
	}
	seen := map[string]bool{}
	for _, p := range got {
		if seen[p.key] {
			continue
		}
		seen[p.key] = true
		if v, ok := reflect.StructTag(tag).Lookup(p.key); !ok || v != p.value {
			t.Fatalf("Tag(%q) reads %q=%q; reflect's Lookup gives %q, %v", tag, p.key, p.value, v, ok)
		}
	}
}

func TestTagRefusesWhatIsNotAListOfPairs(t *testing.T) {
	for _, tag := range []string{"k", "k:", `k:"`, `k:"v`, `:"v"`, `"k":"v"`, "k\x7f:\"v\"", `k :"v"`, `k: "v"`, `k:'v'`} {
		if got, err := parser.Tag(tag, &pairs{}); !errors.Is(err, parser.ErrSyntax) {
			t.Errorf("Tag(%q) = %q, %v; want ErrSyntax", tag, got, err)
		}
	}
	if got, err := parser.Tag(`k:"\q"`, &pairs{}); !errors.Is(err, strconv.ErrSyntax) {
		t.Errorf(`Tag(k:"\q") = %q, %v; want strconv's ErrSyntax`, got, err)
	}
	if got, err := parser.Tag("", &pairs{}); err != nil || len(got) != 0 {
		t.Errorf(`Tag("") = %q, %v; want no pair`, got, err)
	}
}
