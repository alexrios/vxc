package checker_test

func f() {
	a := 10
	switch a {
	case 5:
		// ...
	/*! consider to make `default` case as first or as last case */
	default: //@ diag("defaultCaseOrder: consider to make `default` case as first or as last case") diag("commentFormatting: put a space between `//` and comment text")
		// ...
	case 42:
		// ...
	}
}
