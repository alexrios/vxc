package checker_test

func f() {
	a := []int{}

	/*! len(a) >= 0 is always true */
	_ = len(a) >= 0 //@ diag(`sloppyLen: len(a) >= 0 is always true`) diag("commentFormatting: put a space between `//` and comment text")
	/*! len(a) < 0 is always false */
	_ = len(a) < 0 //@ diag(`sloppyLen: len(a) < 0 is always false`) diag("commentFormatting: put a space between `//` and comment text")
	/*! len(a) <= 0 can be len(a) == 0 */
	_ = len(a) <= 0 //@ diag(`sloppyLen: len(a) <= 0 can be len(a) == 0`) diag("commentFormatting: put a space between `//` and comment text")
}
