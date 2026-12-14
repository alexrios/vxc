package main

import (
	"fmt"
	"io/ioutil"
	"os"
)

func a() {
	fmt.Println("a")
	ioutil.WriteFile("foo.txt", []byte("bar"), os.ModeExclusive) //@ diag("G104: Errors unhandled")
}

func main() {
	a()
}
