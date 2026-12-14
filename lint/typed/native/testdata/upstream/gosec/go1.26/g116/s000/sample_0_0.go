package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// This comment contains bidirectional unicode: access‮⁦ granted⁩‭
	isAdmin := false
	fmt.Println("Access status:", isAdmin)
}
