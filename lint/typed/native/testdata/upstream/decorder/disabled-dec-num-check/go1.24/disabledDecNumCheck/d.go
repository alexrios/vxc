package disabledDecNumCheck

var da = 1

const db = 1 //@ diag(re`const must not be placed after var`)

type dd int //@ diag(re`type must not be placed after const`)

func init() {}

func init() {}

func dg() {}
