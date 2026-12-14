package main

import "fmt"

func main() {

	s := make([]byte, 0, 4)

	fmt.Println(s[:5]) //@ diag("G602: slice bounds out of range")
	fmt.Println(s[7])  //@ diag("G602: slice index out of range")

}
