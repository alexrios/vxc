package disabledDecNumCheck

func ca() {}

type cc int //@ diag(re`type must not be placed after func \(desired order: type,const,var,func\)`)

const cd = 1 //@ diag(re`const must not be placed after func \(desired order: type,const,var,func\)`)

var ce = 1 //@ diag(re`var must not be placed after func \(desired order: type,const,var,func\)`)
