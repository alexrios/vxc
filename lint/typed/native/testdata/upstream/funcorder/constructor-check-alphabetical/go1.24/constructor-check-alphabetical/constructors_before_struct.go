package simple

func NewOtherMyStruct() (m *MyStruct) { //@ diag(re`should be placed after the struct declaration`)
	m = &MyStruct{Name: "John"}
	return
}

func NewMyStruct() *MyStruct { //@ diag(re`should be placed after the struct declaration`) diag(re`constructor \"NewMyStruct\" for struct \"MyStruct\" should be placed before constructor \"NewOtherMyStruct\"`)
	return &MyStruct{Name: "John"}
}

func MustMyStruct() *MyStruct { //@ diag(re`should be placed after the struct declaration`) diag(re`constructor \"MustMyStruct\" for struct \"MyStruct\" should be placed before constructor \"NewMyStruct\"`)
	return NewMyStruct()
}

type MyStruct struct {
	Name string
}

func (m MyStruct) lenName() int {
	return len(m.Name)
}

func (m MyStruct) GetName() string {
	return m.Name
}

func (m *MyStruct) SetName(name string) {
	m.Name = name
}
