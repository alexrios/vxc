package checker_test

import (
	"bytes"
	"strings"
)

func sink(args ...interface{}) {}

func lenIndex(xs []int, ys []string) {
	/*! index expr always panics; maybe you wanted xs[len(xs)-1]? */
	_ = xs[len(xs)] //@ diag(`offBy1: index expr always panics; maybe you wanted xs[len(xs)-1]?`) diag("commentFormatting: put a space between `//` and comment text")
	/*! index expr always panics; maybe you wanted ys[len(ys)-1]? */
	_ = ys[len(ys)] //@ diag(`offBy1: index expr always panics; maybe you wanted ys[len(ys)-1]?`) diag("commentFormatting: put a space between `//` and comment text")
}

func indexSlicing() {
	var s string
	var b []byte

	{
		start := strings.Index(s, "/")
		/*! Index() can return -1; maybe you wanted to do s[start+1:] */
		_ = s[start:] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do s[start+1:]`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		start := bytes.Index(b, []byte("/"))
		/*! Index() can return -1; maybe you wanted to do b[start+1:] */
		_ = b[start:] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do b[start+1:]`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		/*! Index() can return -1; maybe you wanted to do Index()+1 */
		_ = s[strings.Index(s, "/"):] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do Index()+1`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		/*! Index() can return -1; maybe you wanted to do Index()+1 */
		_ = b[bytes.Index(b, []byte("/")):] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do Index()+1`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		start := strings.Index(s, "/")
		/*! Index() can return -1; maybe you wanted to do s[start+1:] */
		res := s[start:] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do s[start+1:]`) diag("commentFormatting: put a space between `//` and comment text")
		sink(res)
	}
	{
		start := bytes.Index(b, []byte("/"))
		/*! Index() can return -1; maybe you wanted to do b[start+1:] */
		res := b[start:] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do b[start+1:]`) diag("commentFormatting: put a space between `//` and comment text")
		sink(res)
	}

	{
		/*! Index() can return -1; maybe you wanted to do Index()+1 */
		sink(s[:strings.Index(s, "/")]) //@ diag(`offBy1: Index() can return -1; maybe you wanted to do Index()+1`) diag("commentFormatting: put a space between `//` and comment text")
	}

	{
		/*! Index() can return -1; maybe you wanted to do Index()+1 */
		sink(b[:bytes.Index(b, []byte("/"))]) //@ diag(`offBy1: Index() can return -1; maybe you wanted to do Index()+1`) diag("commentFormatting: put a space between `//` and comment text")
	}

	{
		end := strings.Index(s, "/")
		/*! Index() can return -1; maybe you wanted to do s[:end+1] */
		res := s[:end] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do s[:end+1]`) diag("commentFormatting: put a space between `//` and comment text")
		sink(res)
	}

	{
		end := bytes.Index(b, []byte("/"))
		/*! Index() can return -1; maybe you wanted to do b[:end+1] */
		res := b[:end] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do b[:end+1]`) diag("commentFormatting: put a space between `//` and comment text")
		sink(res)
	}

	{
		end := strings.Index(s, "/")
		/*! Index() can return -1; maybe you wanted to do s[:end+1] */
		_ = s[:end] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do s[:end+1]`) diag("commentFormatting: put a space between `//` and comment text")
	}

	{
		end := bytes.Index(b, []byte("/"))
		/*! Index() can return -1; maybe you wanted to do b[:end+1] */
		_ = b[:end] //@ diag(`offBy1: Index() can return -1; maybe you wanted to do b[:end+1]`) diag("commentFormatting: put a space between `//` and comment text")
	}
}
