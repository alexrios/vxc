package testdata

import stderr "errors"

func DefineBad9() error {
	return stderr.New("bad defined 29") //@ diag(re`do not define dynamic errors, use wrapped static errors instead: `)
}
