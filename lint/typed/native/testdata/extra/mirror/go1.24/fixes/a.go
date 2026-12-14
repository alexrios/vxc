package fixes

import (
	"bytes"
	. "bytes"
	bb "bytes"
	"hash/maphash"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

func Plain(s string, b []byte, r rune, f *os.File, w *bytes.Buffer, re *regexp.Regexp) {
	_ = bytes.NewBuffer([]byte("x"))
	_ = bytes.NewBufferString(string(b))
	_ = bytes.Compare([]byte(s), []byte(s))
	_ = bytes.Compare([]byte(s), b)
	_ = bytes.Contains(b, []byte(s))
	_ = NewBuffer([]byte("dot"))
	_ = bb.NewBuffer([]byte("alias"))
	_ = bytes.Equal([]byte(s), b)
	_ = bytes.ContainsRune([]byte(s), 'x')
	_ = maphash.String(maphash.MakeSeed(), string(b))
	_ = maphash.Bytes(maphash.MakeSeed(), []byte(s))
	_ = utf8.RuneCount([]byte(s))
	_ = utf8.RuneCountInString(string(b))
	_, _ = f.Write([]byte(s))
	_, _ = f.WriteString(string(b))
	_, _ = w.Write([]byte(s))
	_, _ = w.WriteString(string(r))
	_, _ = w.WriteString(s)
	_ = re.Match([]byte(s))
	_ = re.MatchString(string(b))
	_ = strings.Compare(string(b), s)
	_, _ = w.Write([]byte(
		s))
	_, _ = w.WriteString(string(
		r))
}
