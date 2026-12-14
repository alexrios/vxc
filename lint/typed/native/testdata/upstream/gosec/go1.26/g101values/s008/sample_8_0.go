package main

import "fmt"

func main() {
	compareGoogleAPI := "test"
	if compareGoogleAPI == "AIzajtGS_aJGkoiAmSbXzu9I-1eytAi9Lrlh-vT" { //@ diag("G101: Potential hardcoded credentials: Google API Key")
		fmt.Println(compareGoogleAPI)
	}
}
