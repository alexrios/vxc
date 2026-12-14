package a

func a() {}

var b = 1

const c = 1 //@ diag(re`const must not be placed after var`)
