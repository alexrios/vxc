package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains PDF (Pop Directional Formatting) U+202C
	formatted := "Text with ‬formatting"
	fmt.Println(formatted)
}
