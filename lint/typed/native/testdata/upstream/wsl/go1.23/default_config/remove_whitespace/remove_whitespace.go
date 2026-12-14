package testpkg

import "fmt"

func RemoveWhitespaceNoComments() { //@ diag(re`block should not start with a whitespace`)

	a := 1
	if a < 2 { //@ diag(re`block should not start with a whitespace`)

		a = 2

	} //@ diag(re`block should not end with a whitespace`)

	switch { //@ diag(re`block should not start with a whitespace`)

	case true:
		fmt.Println("true")

	default:
		fmt.Println("false")

	} //@ diag(re`block should not end with a whitespace`)

	_ = a

} //@ diag(re`block should not end with a whitespace`)

// RemoveWhiteSpaceWithComments keeps comments even when removing newlines.
func RemoveWhiteSpaceWithComments() { //@ diag(re`block should not start with a whitespace`)
	// This comment should be kept

	a := 1
	if a < 2 { //@ diag(re`block should not start with a whitespace`)

		// This comment should be kept
		a = 2
		// This comment should be kept

	} //@ diag(re`block should not end with a whitespace`)

	if a > 2 { //@ diag(re`block should not start with a whitespace`)
		// This comment should be kept

		a = 2

		// This comment should be kept
	} //@ diag(re`block should not end with a whitespace`)

	if a > 3 { //@ diag(re`block should not start with a whitespace`)

		// This comment should be kept

		a = 2

		// This comment should be kept

	} //@ diag(re`block should not end with a whitespace`)

	_ = a

	// This comment should be kept as well
} //@ diag(re`block should not end with a whitespace`)

func MultipleCommentsAreSorted() {
	switch 1 {
	case 1: //@ diag(re`block should not start with a whitespace`)
		// Comment

		// Comment
		fmt.Println("1")
	case 2: //@ diag(re`block should not start with a whitespace`)
		// Comment

		// Comment
		fmt.Println("2")
	}
}

func ExampleT() {
	fmt.Println("output")

	// Output: output
}
