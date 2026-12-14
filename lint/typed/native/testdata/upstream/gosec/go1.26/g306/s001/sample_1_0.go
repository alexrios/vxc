package main

import (
	"io/ioutil"
	"os"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}

func main() {
	content := []byte("hello\ngo\n")
	err := ioutil.WriteFile("/tmp/dat1", content, os.ModePerm) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	check(err)
}
