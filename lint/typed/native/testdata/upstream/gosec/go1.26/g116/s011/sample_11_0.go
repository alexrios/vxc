package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains RLM (Right-to-Left Mark) U+200F
	marked := "Text ‏marked"
	fmt.Println(marked)
}
