package checker_test

import (
	"bytes"
	"strings"
)

func goodStringsReplace(s, from, to string) {
	_ = strings.Replace(s, from, to, -1) //@ diag("wrapperFunc: use strings.ReplaceAll method in `strings.Replace(s, from, to, -1)`") diag("commentFormatting: put a space between `//` and comment text")
}

func goodStringsSplitN(s, sep string) {
	_ = strings.SplitN(s, sep, -1) //@ diag("wrapperFunc: use strings.Split method in `strings.SplitN(s, sep, -1)`") diag("commentFormatting: put a space between `//` and comment text")
}

func goodBytesReplace(s, from, to []byte) {
	_ = bytes.Replace(s, from, to, -1) //@ diag("wrapperFunc: use bytes.ReplaceAll method in `bytes.Replace(s, from, to, -1)`") diag("commentFormatting: put a space between `//` and comment text")
}

func goodBytesSplitN(s, sep []byte) {
	_ = bytes.SplitN(s, sep, -1)
}

func goodAppend(xs []int) {
	_ = append(xs, xs[0])
	_ = append(xs[2:], 10)
}
