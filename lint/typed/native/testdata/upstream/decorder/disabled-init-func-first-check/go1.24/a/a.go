package a

func ca() {}

type cc int //@ diag(re`type must not be placed after func`)
