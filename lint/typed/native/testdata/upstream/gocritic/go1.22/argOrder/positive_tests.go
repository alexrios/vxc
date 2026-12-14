package checker_test

import (
	"bytes"
	"strings"
)

func badArgOrder(s string, b []byte) {
	/*! "http://" and s arguments order looks reversed */
	_ = strings.HasPrefix("http://", s) //@ diag(`argOrder: "http://" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")

	/*! []byte("http://") and b arguments order looks reversed */
	_ = bytes.HasPrefix([]byte("http://"), b) //@ diag(`argOrder: []byte("http://") and b arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
	/*! []byte{'h', 't', 't', 'p', ':', '/', '/'} and b arguments order looks reversed */
	_ = bytes.HasPrefix([]byte{'h', 't', 't', 'p', ':', '/', '/'}, b) //@ diag(`argOrder: []byte{'h', 't', 't', 'p', ':', '/', '/'} and b arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")

	/*! ":" and s arguments order looks reversed */
	_ = strings.Contains(":", s) //@ diag(`argOrder: ":" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
	/*! []byte(":") and b arguments order looks reversed */
	_ = bytes.Contains([]byte(":"), b) //@ diag(`argOrder: []byte(":") and b arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")

	/*! ":" and s arguments order looks reversed */
	_ = strings.TrimPrefix(":", s) //@ diag(`argOrder: ":" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
	/*! []byte(":") and b arguments order looks reversed */
	_ = bytes.TrimPrefix([]byte(":"), b) //@ diag(`argOrder: []byte(":") and b arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")

	/*! ":" and s arguments order looks reversed */
	_ = strings.TrimSuffix(":", s) //@ diag(`argOrder: ":" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
	/*! []byte(":") and b arguments order looks reversed */
	_ = bytes.TrimSuffix([]byte(":"), b) //@ diag(`argOrder: []byte(":") and b arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")

	/*! "/" and s arguments order looks reversed */
	_ = strings.Split("/", s) //@ diag(`argOrder: "/" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
	/*! []byte("/") and b arguments order looks reversed */
	_ = bytes.Split([]byte("/"), b) //@ diag(`argOrder: []byte("/") and b arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
}

func argubleCases(s string) {
	// It's possible to use strings.Contains as a "check element presents in a set".
	// But that usage is somewhat rare and can be implemented via sorted []string
	// search or a map[string]bool/map[string]struct{}.

	/*! "uint uint8 uint16 uint32" and s arguments order looks reversed */
	_ = strings.Contains("uint uint8 uint16 uint32", s) //@ diag(`argOrder: "uint uint8 uint16 uint32" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")

	// Code below removes "optional " prefix if s="optional ".
	// But this is not the most clear way to do it.
	// We accept this false positive as it can be fixed
	// by assigning a string literal to a variable, for example.

	/*! "optional foo bar" and s arguments order looks reversed */
	_ = strings.TrimPrefix("optional foo bar", s) //@ diag(`argOrder: "optional foo bar" and s arguments order looks reversed`) diag("commentFormatting: put a space between `//` and comment text")
}
