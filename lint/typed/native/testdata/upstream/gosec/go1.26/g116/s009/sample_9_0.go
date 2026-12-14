package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains LRO (Left-to-Right Override) U+202D
	override := "Text ‭override"
	fmt.Println(override)
}
