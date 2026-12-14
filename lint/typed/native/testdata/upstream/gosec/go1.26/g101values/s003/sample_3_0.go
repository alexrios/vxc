package main

import "fmt"

func main() {
	githubToken := "ghp_iR54dhCYg9Tfmoywi9xLmmKZrrnAw438BYh3" //@ diag("G101: Potential hardcoded credentials")
	fmt.Println(githubToken)
}
