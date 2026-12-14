package main

import (
	"io"
	"os"
)

func createFile(file string) *os.File {
	f, err := os.Create(file) //@ diag("G304: Potential file inclusion via variable")
	if err != nil {
		panic(err)
	}
	return f
}

func main() {
	s, err := os.Open("src")
	if err != nil {
		panic(err)
	}
	defer s.Close()

	d := createFile("dst")
	defer d.Close()

	_, err = io.Copy(d, s)
	if err != nil {
		panic(err)
	}
}
