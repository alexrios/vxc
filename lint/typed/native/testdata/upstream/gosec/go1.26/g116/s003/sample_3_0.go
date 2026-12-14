package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains LRI (Left-to-Right Isolate) U+2066
	comment := "Safe comment ⁦with hidden text⁩"
	fmt.Println(comment)
}
