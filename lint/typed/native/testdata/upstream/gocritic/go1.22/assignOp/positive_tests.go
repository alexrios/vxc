package checker_test

type object struct {
	count int
}

func verboseAssignments(x, y int, z *int) {
	var o object

	/*! replace `x = x * 2` with `x *= 2` */
	x = x * 2 //@ diag("assignOp: replace `x = x * 2` with `x *= 2`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `x = x + (x * 2)` with `x += (x * 2)` */
	x = x + (x * 2) //@ diag("assignOp: replace `x = x + (x * 2)` with `x += (x * 2)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `x = x - (y - y)` with `x -= (y - y)` */
	x = x - (y - y) //@ diag("assignOp: replace `x = x - (y - y)` with `x -= (y - y)`") diag("dupSubExpr: suspicious identical LHS and RHS for `-` operator") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `y = y & 1` with `y &= 1` */
	y = y & 1 //@ diag("assignOp: replace `y = y & 1` with `y &= 1`") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y | 2` with `y |= 2` */
	y = y | 2 //@ diag("assignOp: replace `y = y | 2` with `y |= 2`") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y ^ y` with `y ^= y` */
	y = y ^ y //@ diag("assignOp: replace `y = y ^ y` with `y ^= y`") diag("dupSubExpr: suspicious identical LHS and RHS for `^` operator") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y << 3` with `y <<= 3` */
	y = y << 3 //@ diag("assignOp: replace `y = y << 3` with `y <<= 3`") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y >> uint(x)` with `y >>= uint(x)` */
	y = y >> uint(x) //@ diag("assignOp: replace `y = y >> uint(x)` with `y >>= uint(x)`") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y &^ (1 << 10)` with `y &^= (1 << 10)` */
	y = y &^ (1 << 10) //@ diag("assignOp: replace `y = y &^ (1 << 10)` with `y &^= (1 << 10)`") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y + 1` with `y++` */
	y = y + 1 //@ diag("assignOp: replace `y = y + 1` with `y++`") diag("commentFormatting: put a space between `//` and comment text")
	/*! replace `y = y - 1` with `y--` */
	y = y - 1 //@ diag("assignOp: replace `y = y - 1` with `y--`") diag("commentFormatting: put a space between `//` and comment text")

	for {
		/*! replace `o.count = o.count / 2` with `o.count /= 2` */
		o.count = o.count / 2 //@ diag("assignOp: replace `o.count = o.count / 2` with `o.count /= 2`") diag("commentFormatting: put a space between `//` and comment text")
		/*! replace `*z = *z % 2` with `*z %= 2` */
		*z = *z % 2 //@ diag("assignOp: replace `*z = *z % 2` with `*z %= 2`") diag("commentFormatting: put a space between `//` and comment text")
	}
}
