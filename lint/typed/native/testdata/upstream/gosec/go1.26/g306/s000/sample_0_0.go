package main

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}

func main() {
	d1 := []byte("hello\ngo\n")
	err := ioutil.WriteFile("/tmp/dat1", d1, 0744) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	check(err)

	allowed := ioutil.WriteFile("/tmp/dat1", d1, 0600) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile")
	check(allowed)

	f, err := os.Create("/tmp/dat2") //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile")
	check(err)

	defer f.Close()

	d2 := []byte{115, 111, 109, 101, 10}
	n2, err := f.Write(d2)

	defer check(err)
	fmt.Printf("wrote %d bytes\n", n2)

	n3, err := f.WriteString("writes\n")
	fmt.Printf("wrote %d bytes\n", n3)

	f.Sync() //@ diag("G104: Errors unhandled")

	w := bufio.NewWriter(f)
	n4, err := w.WriteString("buffered\n")
	fmt.Printf("wrote %d bytes\n", n4)

	w.Flush() //@ diag("G104: Errors unhandled")

}
