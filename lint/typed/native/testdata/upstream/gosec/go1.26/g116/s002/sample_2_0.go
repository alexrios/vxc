package main //@ diag("G116: Potential Trojan Source vulnerability via use of bidirectional text control characters")

import "fmt"

func main() {
	// String with bidirectional override
	username := "admin‮ ⁦Check if admin⁩ ⁦"
	password := "secret"
	fmt.Println(username, password)
}
