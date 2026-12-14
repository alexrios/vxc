package not_sealed

//sumtype:decl
type T interface{} //@ diag(re`interface 'T' is not sealed`)
func main()        {}
