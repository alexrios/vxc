package checker_test

import (
	"io"
)

type underlyingReader io.Reader

func redundantTypeAsserts(eface interface{}, r io.Reader, rc io.ReadCloser) {
	/*! type assertion from/to types are identical */
	_ = rc.(io.ReadCloser) //@ diag(`sloppyTypeAssert: type assertion from/to types are identical`) diag("commentFormatting: put a space between `//` and comment text")
}
