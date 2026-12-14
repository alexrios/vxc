package checker_test

func bad1(retVal []int, start int) {
	/*! `i > start` in loop; probably meant `i < start`? */
	for i := 0; i > start; i++ { //@ diag("badCond: `i > start` in loop; probably meant `i < start`?") diag("commentFormatting: put a space between `//` and comment text")
		retVal[i] = 0
	}

	/*! `start < i` in loop; probably meant `start > i`? */
	for i := 0; start < i; i++ { //@ diag("badCond: `start < i` in loop; probably meant `start > i`?") diag("commentFormatting: put a space between `//` and comment text")
		retVal[i] = 0
	}
}

func bad2(x int) {
	/*! `x < -10 && x > 10` condition is always false */
	if x < -10 && x > 10 { //@ diag("badCond: `x < -10 && x > 10` condition is always false") diag("commentFormatting: put a space between `//` and comment text")
	}

	/*! `(x < -10) && x > 10` condition is always false */
	_ = (x < -10) && x > 10 //@ diag("badCond: `(x < -10) && x > 10` condition is always false") diag("commentFormatting: put a space between `//` and comment text")
	/*! `x < -10 && (x > 10)` condition is always false */
	_ = x < -10 && (x > 10) //@ diag("badCond: `x < -10 && (x > 10)` condition is always false") diag("commentFormatting: put a space between `//` and comment text")
	/*! `(x < -10) && (x > 10)` condition is always false */
	_ = (x < -10) && (x > 10) //@ diag("badCond: `(x < -10) && (x > 10)` condition is always false") diag("commentFormatting: put a space between `//` and comment text")
}

func bad3(x int) {
	/*! `x == 10 && x == 20` condition is suspicious */
	_ = x == 10 && x == 20 //@ diag("badCond: `x == 10 && x == 20` condition is suspicious") diag("commentFormatting: put a space between `//` and comment text")
	/*! `(x == 10) && x == 20` condition is suspicious */
	_ = (x == 10) && x == 20 //@ diag("badCond: `(x == 10) && x == 20` condition is suspicious") diag("commentFormatting: put a space between `//` and comment text")
	/*! `x == 10 && (x == 20)` condition is suspicious */
	_ = x == 10 && (x == 20) //@ diag("badCond: `x == 10 && (x == 20)` condition is suspicious") diag("commentFormatting: put a space between `//` and comment text")
	/*! `(x == 10) && (x == 20)` condition is suspicious */
	_ = (x == 10) && (x == 20) //@ diag("badCond: `(x == 10) && (x == 20)` condition is suspicious") diag("commentFormatting: put a space between `//` and comment text")

	// This one is (probably) not an error, but can be written
	// in another way, like `x == 10 && y == 10`.
	var y int
	/*! `x == 10 && x == y` condition is suspicious */
	_ = x == 10 && x == y //@ diag("badCond: `x == 10 && x == y` condition is suspicious") diag("commentFormatting: put a space between `//` and comment text")
}
