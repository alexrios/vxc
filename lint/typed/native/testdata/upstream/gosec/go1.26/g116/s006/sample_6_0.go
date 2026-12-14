package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains LRE (Left-to-Right Embedding) U+202A
	embedded := "Text with ‪embedded‬ content"
	fmt.Println(embedded)
}
