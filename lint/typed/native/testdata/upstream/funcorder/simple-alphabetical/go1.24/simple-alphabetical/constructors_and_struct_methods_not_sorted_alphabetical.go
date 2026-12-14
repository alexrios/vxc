package simple

type Greetings struct {
}

func NewOtherGreetings() (m *Greetings) {
	m = &Greetings{}
	return
}

func NewGreetings() *Greetings { //@ diag(re`constructor \"NewGreetings\" for struct \"Greetings\" should be placed before constructor \"NewOtherGreetings\"`)
	return &Greetings{}
}

func (m Greetings) GoodMorning() string {
	return "hello"
}

func (m *Greetings) GoodAfternoon(name string) string { //@ diag(re`method \"GoodAfternoon\" for struct \"Greetings\" should be placed before method \"GoodMorning\"`)
	return "bye"
}

func (m Greetings) hello() string {
	return "hello"
}

func (m *Greetings) bye(name string) string { //@ diag(re`method \"bye\" for struct \"Greetings\" should be placed before method \"hello\"`)
	return "bye"
}
