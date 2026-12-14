package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Contains RLI (Right-to-Left Isolate) U+2067
	message := "Normal text ⁧hidden⁩"
	fmt.Println(message)
}
