package example

import "example.com/internal/sample"

func NewDeclared() sample.Doer { // want "NewDeclared returns interface \\(example.com/internal/sample.Doer\\)"
	return nil
}
