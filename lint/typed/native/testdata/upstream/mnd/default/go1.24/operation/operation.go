package operation

func example() {
	var y int
	_ = y * 20 //@ diag(re`Magic\ number:\ 20`)
}

func example2() {
	var y int
	_ = 10 * y //@ diag(re`Magic\ number:\ 10`)
}

func example3() {
	var y int
	_ = 5 * y * 6 //@ diag(re`Magic\ number:\ 5`)//@ diag(re`Magic\ number:\ 6`)
}

func example4() {
	const c = 24
	_ = c + (42 * 10) //@ diag(re`Magic\ number:\ 42`)//@ diag(re`Magic\ number:\ 10`)
}

func example5() {
	var x int32
	if (42 * x) > 10 { //@ diag(re`Magic\ number:\ 42`)//@ diag(re`Magic\ number:\ 10`)
		// ...
	}
}

func example6() {
	var x int32
	if 10 < (x * 42) { //@ diag(re`Magic\ number:\ 42`)//@ diag(re`Magic\ number:\ 10`)
		// ...
	}
}

func example7() {
	var x float32
	if 10 < (x * 1.0) { //@ diag(re`Magic\ number:\ 10`)
	}
}
