package main

import "fmt"

func main() {
	fmt.Println("LEFT-TO-RIGHT-OVERRIDE: '‭'") //@ diag(re`found dangerous unicode character sequence LEFT-TO-RIGHT-OVERRIDE`)
}
