package main

import "fmt"

func main() {
	isAdmin := false
	isSuperAdmin := false
	isAdmin = isAdmin || isSuperAdmin
	/*‮ } ⁦if (isAdmin)⁩ ⁦ begin admins only */ //@ diag(re`found dangerous unicode character sequence LEFT-TO-RIGHT-ISOLATE`) //@ diag(re`found dangerous unicode character sequence RIGHT-TO-LEFT-OVERRIDE`) //@ diag(re`found dangerous unicode character sequence LEFT-TO-RIGHT-ISOLATE`) //@ diag(re`found dangerous unicode character sequence POP-DIRECTIONAL-ISOLATE`)
	fmt.Println("You are an admin.")
	/* end admins only ‮ { ⁦*/ //@ diag(re`found dangerous unicode character sequence LEFT-TO-RIGHT-ISOLATE`) //@ diag(re`found dangerous unicode character sequence RIGHT-TO-LEFT-OVERRIDE`)
}
