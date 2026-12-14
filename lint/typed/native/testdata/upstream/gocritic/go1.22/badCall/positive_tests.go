package checker_test

import (
	"bytes"
	"path/filepath"
	"strings"
)

func badStringsReplace(s, from, to string) {
	/*! suspicious arg 0, probably meant -1 */
	_ = strings.Replace(s, from, to, 0) //@ diag(`badCall: suspicious arg 0, probably meant -1`) diag("commentFormatting: put a space between `//` and comment text")
}

func badStringsSplitN(s, sep string) {
	/*! suspicious arg 0, probably meant -1 */
	_ = strings.SplitN(s, sep, 0) //@ diag(`badCall: suspicious arg 0, probably meant -1`) diag("commentFormatting: put a space between `//` and comment text")
}

func badBytesReplace(s, from, to []byte) {
	/*! suspicious arg 0, probably meant -1 */
	_ = bytes.Replace(s, from, to, 0) //@ diag(`badCall: suspicious arg 0, probably meant -1`) diag("commentFormatting: put a space between `//` and comment text")
}

func badBytesSplitN(s, sep []byte) {
	/*! suspicious arg 0, probably meant -1 */
	_ = bytes.SplitN(s, sep, 0) //@ diag(`badCall: suspicious arg 0, probably meant -1`) diag("commentFormatting: put a space between `//` and comment text")
}

func badAppend(xs []int) {
	/*! no-op append call, probably missing arguments */
	_ = append(xs) //@ diag(`badCall: no-op append call, probably missing arguments`) diag("commentFormatting: put a space between `//` and comment text")
	/*! no-op append call, probably missing arguments */
	_ = append(xs[2:]) //@ diag(`badCall: no-op append call, probably missing arguments`) diag("commentFormatting: put a space between `//` and comment text")
}

func badFilepathJoin(s string) {
	/*! suspicious Join on 1 argument */
	_ = filepath.Join(s) //@ diag(`badCall: suspicious Join on 1 argument`) diag("commentFormatting: put a space between `//` and comment text")
}
