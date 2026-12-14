package disabledDecNumCheck

type aa int
type ab int //@ diag(re`multiple "type" declarations are not allowed; use parentheses instead`)

const ac = 1
const ad = 1 //@ diag(re`multiple "const" declarations are not allowed; use parentheses instead`)

var ae = 1
var af = 1
