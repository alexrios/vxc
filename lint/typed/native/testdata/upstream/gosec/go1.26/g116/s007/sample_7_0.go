package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains RLE (Right-to-Left Embedding) U+202B
	rtlEmbedded := "Text with ‫embedded‬ content"
	fmt.Println(rtlEmbedded)
}
