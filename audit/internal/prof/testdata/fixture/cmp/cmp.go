package cmp

type state struct{}

var Sink []byte

//go:noinline
func (s *state) callTTBFunc(n int) {
	Sink = make([]byte, n)
}

//go:noinline
func (s *state) compareSlice(n int) {
	s.callTTBFunc(n)
}

func CompareSlice(n int) {
	new(state).compareSlice(n)
}

func CompareOne(n int) {
	new(state).callTTBFunc(n)
}
