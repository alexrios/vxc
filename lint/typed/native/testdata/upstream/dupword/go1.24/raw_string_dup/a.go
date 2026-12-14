package raw_string_dup

func example() string {
	const s = `hello the the world` //@ diag(re`Duplicate words \(the\) found`)
	return s
}
