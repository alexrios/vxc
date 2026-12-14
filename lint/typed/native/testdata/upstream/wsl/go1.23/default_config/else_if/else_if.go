package testdata

func fn() {
	if true { //@ diag(re`block should not start with a whitespace`)

		fmt.Println("a")
	}

	if true {
		fmt.Println("a")
	} else if false { //@ diag(re`block should not start with a whitespace`)

		fmt.Println("b")
	} else { //@ diag(re`block should not start with a whitespace`)

		fmt.Println("c")
		fmt.Println("c")
		fmt.Println("c")
		return //@ diag(re`return statements should not be cuddled if block has more than two lines`)

	} //@ diag(re`block should not end with a whitespace`)
}
