package checker_test

import (
	"fmt"
	"io"

	"example.com/examplepkg"
)

func _() {
	/*! suspicious reassignment of error from another package */
	examplepkg.FooError = nil

	/*! suspicious reassignment of error from another package */
	examplepkg.FooError = fmt.Errorf("your error is: %w", io.EOF)
}
