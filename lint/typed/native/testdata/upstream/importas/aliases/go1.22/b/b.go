package b

import (
	fff "fmt"
	"io"
	stdos "os"
)

func ImportAsWrongAlias() {
	fff.Println("foo")
	stdos.Stdout.WriteString("bar")
	io.Pipe()
}
