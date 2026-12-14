package checker_test

func warnings() {
	/*! replace 'switch true {}' with 'switch {}' */
	switch true { //@ diag(`switchTrue: replace 'switch true {}' with 'switch {}'`) diag("commentFormatting: put a space between `//` and comment text")
	}

	/*! replace 'switch true {}' with 'switch {}' */
	switch true { //@ diag(`switchTrue: replace 'switch true {}' with 'switch {}'`) diag("commentFormatting: put a space between `//` and comment text")
	case true && false:
		println("1")
	case false && true:
		fallthrough
	default:
		println("2")
	}

	/*! replace 'switch true := false; true {}' with 'switch true := false; {}' */
	switch true := false; true { //@ diag(`switchTrue: replace 'switch true := false; true {}' with 'switch true := false; {}'`) diag("commentFormatting: put a space between `//` and comment text")
	case 1 < 0:
	case -1 > 0:
	}

	/*! replace 'switch _ = true; true {}' with 'switch _ = true; {}' */
	switch _ = true; true { //@ diag(`switchTrue: replace 'switch _ = true; true {}' with 'switch _ = true; {}'`) diag("commentFormatting: put a space between `//` and comment text")
	}
}
