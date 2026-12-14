package main

import "fmt"

func main() {
	accessLevel := "user"
	if accessLevel != "user‮ ⁦// Check if admin⁩ ⁦" { //@ diag(re`found dangerous unicode character sequence POP-DIRECTIONAL-ISOLATE`) //@ diag(re`found dangerous unicode character sequence RIGHT-TO-LEFT-OVERRIDE`) //@ diag(re`found dangerous unicode character sequence LEFT-TO-RIGHT-ISOLATE`) //@ diag(re`found dangerous unicode character sequence LEFT-TO-RIGHT-ISOLATE`)
		fmt.Println("You are an admin.")
	}
}
