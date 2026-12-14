package checker_test

func sliceArrayMultipleTimes() {
	var xs [3]int

	/*! could simplify xs[:][:] to xs[:] */
	_ = xs[:][:] //@ diag(`unslice: could simplify xs[:][:] to xs[:]`) diag("commentFormatting: put a space between `//` and comment text")

	/*! could simplify xs[:][:][:] to xs[:][:] */
	/*! could simplify xs[:][:] to xs[:] */
	_ = xs[:][:][:] //@ diag(`unslice: could simplify xs[:][:][:] to xs[:][:]`) diag(`unslice: could simplify xs[:][:] to xs[:]`) diag("commentFormatting: put a space between `//` and comment text")
}

func dullStringSlicing() {
	var s string

	/*! could simplify s[:] to s */
	_ = s[:] //@ diag(`unslice: could simplify s[:] to s`) diag("commentFormatting: put a space between `//` and comment text")

	/*! could simplify s[:][:] to s[:] */
	/*! could simplify s[:] to s */
	_ = s[:][:] //@ diag(`unslice: could simplify s[:][:] to s[:]`) diag(`unslice: could simplify s[:] to s`) diag("commentFormatting: put a space between `//` and comment text")

	/*! could simplify s[:][:][:] to s[:][:] */
	/*! could simplify s[:][:] to s[:] */
	/*! could simplify s[:] to s */
	_ = s[:][:][:] //@ diag(`unslice: could simplify s[:][:][:] to s[:][:]`) diag(`unslice: could simplify s[:][:] to s[:]`) diag(`unslice: could simplify s[:] to s`) diag("commentFormatting: put a space between `//` and comment text")
}

func dullSlicing() {
	{
		var xs []byte
		var ys []byte
		/*! could simplify xs[:] to xs */
		/*! could simplify ys[:] to ys */
		copy(xs[:], ys[:]) //@ diag(`unslice: could simplify xs[:] to xs`) diag(`unslice: could simplify ys[:] to ys`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		var xs []int
		/*! could simplify xs[:] to xs */
		_ = xs[:] //@ diag(`unslice: could simplify xs[:] to xs`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		var xs [][]int
		/*! could simplify xs[0][:] to xs[0] */
		_ = xs[0][:] //@ diag(`unslice: could simplify xs[0][:] to xs[0]`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		var xs []string
		/*! could simplify xs[:] to xs */
		_ = xs[:] //@ diag(`unslice: could simplify xs[:] to xs`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		var xs []struct{}
		/*! could simplify xs[:] to xs */
		_ = xs[:] //@ diag(`unslice: could simplify xs[:] to xs`) diag("commentFormatting: put a space between `//` and comment text")

		/*! could simplify xs[:][:] to xs[:] */
		/*! could simplify xs[:] to xs */
		_ = xs[:][:] //@ diag(`unslice: could simplify xs[:][:] to xs[:]`) diag(`unslice: could simplify xs[:] to xs`) diag("commentFormatting: put a space between `//` and comment text")

		/*! could simplify xs[:][:][:] to xs[:][:] */
		/*! could simplify xs[:][:] to xs[:] */
		/*! could simplify xs[:] to xs */
		_ = xs[:][:][:] //@ diag(`unslice: could simplify xs[:][:][:] to xs[:][:]`) diag(`unslice: could simplify xs[:][:] to xs[:]`) diag(`unslice: could simplify xs[:] to xs`) diag("commentFormatting: put a space between `//` and comment text")
	}
	{
		var xs map[string][][]int
		/*! could simplify xs["0"][0][:] to xs["0"][0] */
		_ = xs["0"][0][:] //@ diag(`unslice: could simplify xs["0"][0][:] to xs["0"][0]`) diag("commentFormatting: put a space between `//` and comment text")
	}
}
