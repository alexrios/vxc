package variants

import (
	b "bytes"
	f "fmt"
	"io"
	h "net/http"
	ht "net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Buffer = []byte
type Moment = time.Time
type Pattern = regexp.Regexp

type Exported struct {
	sync.RWMutex
	*sync.Mutex
}
type Generic[T any] struct{ sync.Mutex }
type Alias = struct{ sync.Mutex }
type Grouped struct {
	sync.Mutex `json:"-"`
}

func mismatch(err error) error { return err }

func variants(buf Buffer, s string, t Moment, p *Pattern, w h.ResponseWriter, args []any, err error) {
	_ = string(buf) == ""
	_ = t.Unix() / 1000
	_ = p.Match([]byte(s))
	_ = b.Repeat([]byte{0x0}, 1)
	_ = strings.ToLower(s) == strings.ToUpper(s)
	_ = strings.ToLower(s) == strings.ToLower(s)
	_ = strings.Join([]string{s, "x"}, "")
	_ = ht.NewRequest("GET", s, nil)
	_, _ = h.NewRequest("GET", s, nil)
	if err != nil {
		h.Error(w, s, 503)
	} else {
		println(s)
	}
	if other := mismatch(err); err != nil {
		println(other)
	} else {
		println(s)
	}
	_ = f.Errorf(string('a'))
	_ = f.Errorf(string(65))
	_ = f.Sprintf("%s", s)
	_ = f.Sprintf(`%s`, s)
	var out b.Buffer
	io.WriteString(&out, f.Sprint())
	io.WriteString(&out, f.Sprint(args...))
	defer func() { f.Print(args...) }()
	defer func() { f.Println() }()
	sync.OnceFunc(func() {})
	sync.OnceFunc(func() {})
}

func variadic(xs ...any) error { return nil }

func conditions(args []any, err error, s string) {
	if other := variadic(args...); err != nil {
		println(other)
	}
	_ = f.Sprintf("\"%s\"", args...)
	_ = f.Sprintf("%v", args...)
	_ = f.Sprint(args...)
	_ = f.Sprintf("%s", s+"something")
	_ = f.Errorf(string([]byte{0}))
	var xs []float64
	for i := 0; i < len(xs); i++ {
		xs[i] = 0
	}
	var ys []rune
	for i := 0; i < len(ys); i++ {
		ys[i] = '\x00'
	}
	var out b.Buffer
	io.WriteString(&out, s)
	sync.OnceFunc(func() {})
}

func nested() {
	{
		defer println("nested")
	}
	func() { defer println("closure") }()
}
