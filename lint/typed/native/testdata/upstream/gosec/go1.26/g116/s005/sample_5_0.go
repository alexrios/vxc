package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains FSI (First Strong Isolate) U+2068
	text := "Text with ⁨hidden content⁩"
	fmt.Println(text)
}
