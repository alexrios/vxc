package example

type (
	iDoer         interface{}
	iDoerAny      any
	iDoerSpecific int
)

func newIDoer() iDoer { // want "newIDoer returns interface \\(example.com.iDoer\\)"
	return iDoerSpecific(0)
}

func newIDoerAny() iDoerAny { // want "newIDoerAny returns interface \\(example.com.iDoerAny\\)"
	return iDoerSpecific(0)
}

type Fooer interface {
	Foo()
}

type Barer interface {
	Bar()
}

type FooerBarer interface {
	Fooer
	Barer
}

type nameStruct struct{}

func NewNamedStruct() FooerBarer { // want "NewNamedStruct returns interface \\(example.com.FooerBarer\\)"
	return &nameStruct{}
}

func (ns nameStruct) Foo() {}
func (ns nameStruct) Bar() {}
