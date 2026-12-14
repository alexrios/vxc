package customDecOrderAll

var _ = 1

const ca = 1 //@ diag(re`const must not be placed after var \(desired order: const,var\)`)
