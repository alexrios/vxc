package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains LRM (Left-to-Right Mark) U+200E
	lrmText := "Text ‎marked"
	fmt.Println(lrmText)
}
