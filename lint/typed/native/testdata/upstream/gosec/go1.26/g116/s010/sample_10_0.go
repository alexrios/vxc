package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains RLO (Right-to-Left Override) U+202E
	rloText := "Text ‮override"
	fmt.Println(rloText)
}
