package not_interface

//sumtype:decl
type T struct{} //@ diag(re`type 'T' is not an interface`)
func main()     {}
