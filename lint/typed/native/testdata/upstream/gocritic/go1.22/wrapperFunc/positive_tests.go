package checker_test

import (
	"bytes"
	"image"
	"image/draw"
	"net/http"
	"strings"
	"sync"
	"unicode"
)

func f(s string, b []byte, i draw.Image, r image.Rectangle, p image.Point, o draw.Op) {
	var wg sync.WaitGroup
	/*! use WaitGroup.Done method in `wg.Add(-1)` */
	wg.Add(-1) //@ diag("wrapperFunc: use WaitGroup.Done method in `wg.Add(-1)`") diag("commentFormatting: put a space between `//` and comment text")

	var buf bytes.Buffer
	/*! use Buffer.Reset method in `buf.Truncate(0)` */
	buf.Truncate(0) //@ diag("wrapperFunc: use Buffer.Reset method in `buf.Truncate(0)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! use strings.Split method in `strings.SplitN(s, ".", -1)` */
	strings.SplitN(s, ".", -1) //@ diag("wrapperFunc: use strings.Split method in `strings.SplitN(s, \".\", -1)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! use strings.ToTitle method in `strings.Map(unicode.ToTitle, s)` */
	strings.Map(unicode.ToTitle, s) //@ diag("wrapperFunc: use strings.ToTitle method in `strings.Map(unicode.ToTitle, s)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! use strings.ReplaceAll method in `strings.Replace(s, "a", "b", -1)` */
	strings.Replace(s, "a", "b", -1) //@ diag("wrapperFunc: use strings.ReplaceAll method in `strings.Replace(s, \"a\", \"b\", -1)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! suggestion: strings.Contains(s, ":") */
	_ = strings.Index(s, ":") >= 0 //@ diag(`wrapperFunc: suggestion: strings.Contains(s, ":")`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: strings.Contains(s, ":") */
	_ = strings.Index(s, ":") != -1 //@ diag(`wrapperFunc: suggestion: strings.Contains(s, ":")`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: strings.ContainsAny(s, ":") */
	_ = strings.IndexAny(s, ":") >= 0 //@ diag(`wrapperFunc: suggestion: strings.ContainsAny(s, ":")`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: strings.ContainsAny(s, ":") */
	_ = strings.IndexAny(s, ":") != -1 //@ diag(`wrapperFunc: suggestion: strings.ContainsAny(s, ":")`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: strings.ContainsRune(s, ':') */
	_ = strings.IndexRune(s, ':') >= 0 //@ diag(`wrapperFunc: suggestion: strings.ContainsRune(s, ':')`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: strings.ContainsRune(s, ':') */
	_ = strings.IndexRune(s, ':') != -1 //@ diag(`wrapperFunc: suggestion: strings.ContainsRune(s, ':')`) diag("commentFormatting: put a space between `//` and comment text")

	/*! use bytes.Split method in `bytes.SplitN(b, []byte("."), -1)` */
	bytes.SplitN(b, []byte("."), -1) //@ diag("wrapperFunc: use bytes.Split method in `bytes.SplitN(b, []byte(\".\"), -1)`") diag("commentFormatting: put a space between `//` and comment text")
	/*! use bytes.ToUpper method in `bytes.Map(unicode.ToUpper, b)` */
	bytes.Map(unicode.ToUpper, b) //@ diag("wrapperFunc: use bytes.ToUpper method in `bytes.Map(unicode.ToUpper, b)`") diag("commentFormatting: put a space between `//` and comment text")
	/*! use bytes.ToLower method in `bytes.Map(unicode.ToLower, b)` */
	bytes.Map(unicode.ToLower, b) //@ diag("wrapperFunc: use bytes.ToLower method in `bytes.Map(unicode.ToLower, b)`") diag("commentFormatting: put a space between `//` and comment text")
	/*! use bytes.ToTitle method in `bytes.Map(unicode.ToTitle, b)` */
	bytes.Map(unicode.ToTitle, b) //@ diag("wrapperFunc: use bytes.ToTitle method in `bytes.Map(unicode.ToTitle, b)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! use bytes.ReplaceAll method in `bytes.Replace(b, b, b, -1)` */
	bytes.Replace(b, b, b, -1) //@ diag("wrapperFunc: use bytes.ReplaceAll method in `bytes.Replace(b, b, b, -1)`") diag(`dupArg: suspicious duplicated args in bytes.Replace(b, b, b, -1)`) diag("commentFormatting: put a space between `//` and comment text")

	/*! suggestion: bytes.Contains(b, []byte(":")) */
	_ = bytes.Index(b, []byte(":")) >= 0 //@ diag(`wrapperFunc: suggestion: bytes.Contains(b, []byte(":"))`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: bytes.Contains(b, []byte(":")) */
	_ = bytes.Index(b, []byte(":")) != -1 //@ diag(`wrapperFunc: suggestion: bytes.Contains(b, []byte(":"))`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: bytes.ContainsAny(b, ":") */
	_ = bytes.IndexAny(b, ":") >= 0 //@ diag(`wrapperFunc: suggestion: bytes.ContainsAny(b, ":")`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: bytes.ContainsAny(b, ":") */
	_ = bytes.IndexAny(b, ":") != -1 //@ diag(`wrapperFunc: suggestion: bytes.ContainsAny(b, ":")`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: bytes.ContainsRune(b, ':') */
	_ = bytes.IndexRune(b, ':') >= 0 //@ diag(`wrapperFunc: suggestion: bytes.ContainsRune(b, ':')`) diag("commentFormatting: put a space between `//` and comment text")
	/*! suggestion: bytes.ContainsRune(b, ':') */
	_ = bytes.IndexRune(b, ':') != -1 //@ diag(`wrapperFunc: suggestion: bytes.ContainsRune(b, ':')`) diag("commentFormatting: put a space between `//` and comment text")

	/*! use http.NotFoundHandler method in `http.HandlerFunc(http.NotFound)` */
	_ = http.HandlerFunc(http.NotFound) //@ diag("wrapperFunc: use http.NotFoundHandler method in `http.HandlerFunc(http.NotFound)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! use draw.Draw method in `draw.DrawMask(i, r, i, p, nil, image.Point{}, o)` */
	draw.DrawMask(i, r, i, p, nil, image.Point{}, o) //@ diag("wrapperFunc: use draw.Draw method in `draw.DrawMask(i, r, i, p, nil, image.Point{}, o)`") diag("commentFormatting: put a space between `//` and comment text")
}

func stringsCut(s, sep, host, port string) {
	{
		/*! suggestion: host, port, _ = strings.Cut(s, sep) */
		i := strings.Index(s, sep) //@ diag(`wrapperFunc: suggestion: host, port, _ = strings.Cut(s, sep)`) diag("commentFormatting: put a space between `//` and comment text")
		host, port = s[:i], s[i+1:]
	}
	{
		/*! suggestion: host, port, _ = strings.Cut(s, sep) */
		i := strings.Index(s, sep) //@ diag(`wrapperFunc: suggestion: host, port, _ = strings.Cut(s, sep)`) diag("commentFormatting: put a space between `//` and comment text")
		host = s[:i]               //@ diag(`offBy1: Index() can return -1; maybe you wanted to do s[:i+1]`) diag("commentFormatting: put a space between `//` and comment text")
		port = s[i+1:]
	}
	{
		/*! suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... } */
		if i := strings.Index(s, sep); i != -1 { //@ diag(`wrapperFunc: suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... }`) diag("commentFormatting: put a space between `//` and comment text")
			host, port = s[:i], s[i+1:]
		}
		/*! suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... } */
		if i := strings.Index(s, sep); i != -1 { //@ diag(`wrapperFunc: suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... }`) diag("commentFormatting: put a space between `//` and comment text")
			host = s[:i]
			port = s[i+1:]
		}
		/*! suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... } */
		if i := strings.Index(s, sep); i >= 0 { //@ diag(`wrapperFunc: suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... }`) diag("commentFormatting: put a space between `//` and comment text")
			host, port = s[:i], s[i+1:]
		}
		/*! suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... } */
		if i := strings.Index(s, sep); i >= 0 { //@ diag(`wrapperFunc: suggestion: if host, port, ok = strings.Cut(s, sep); ok { ... }`) diag("commentFormatting: put a space between `//` and comment text")
			host = s[:i]
			port = s[i+1:]
		}
	}
}
