package example

import "example.com/github.com/foo/bar"

func s() bar.Buzzer { // want "s returns interface \\(example.com/github.com/foo/bar.Buzzer\\)"
	return nil
}

type f struct{}

func (frec f) Buzz() {}

func (frec f) New() bar.Buzzer { // want "New returns interface \\(example.com/github.com/foo/bar.Buzzer\\)"
	return &f{}
}
