package a_skip_raw_strings

// this comment has the the word //@ diag(re`Duplicate words \(the\) found`)
func A() string {
	return `select the the`
}
