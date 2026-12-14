package field

type t1 byte

func (byte *t1) m1() {} //@ diag(re`^byte: shadows predeclared identifier$`), diag(re`^byte: same name as predeclared identifier$`)
func (t *t1) byte()  {} //@ diag(re`^byte: same name as predeclared identifier$`)

type _ struct {
	int8           //@ diag(re`^int8: same name as predeclared identifier$`)
	int16   uint16 //@ diag(re`^int16: same name as predeclared identifier$`)
	normal  uint16
	recover interface{ uint() uint32 } //@ diag(re`^recover: same name as predeclared identifier$`), diag(re`^uint: same name as predeclared identifier$`)
}

type i1 interface {
	uintptr
	~float64
	normal() uint32
	uint() uint32 //@ diag(re`^uint: same name as predeclared identifier$`)
	new() any     //@ diag(re`^new: same name as predeclared identifier$`)
}
