package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// Trojan source with RLO character
	accessLevel := "user"
	// Actually assigns "nimda" due to bidi chars: accessLevel = "‮nimda"
	if accessLevel == "admin" {
		fmt.Println("Access granted")
	}
}
