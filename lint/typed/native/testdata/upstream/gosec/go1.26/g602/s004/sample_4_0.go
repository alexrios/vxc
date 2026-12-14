package main

import "fmt"

func main() {

	s := make([]byte, 16)

	fmt.Println(s[5:17]) //@ diag("G602: slice bounds out of range")

}
