package raw_string_multiline

func example() string {
	const q = `SELECT the the column //@ diag("Duplicate words (the) found")
FROM table
WHERE id = 1;
`
	return q
}
