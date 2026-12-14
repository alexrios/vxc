package main

func main() {
	_ = map[string]string{ //@ diag("G101: Potential hardcoded credentials")
		"github_token": "ghp_iR54dhCYg9Tfmoywi9xLmmKZrrnAw438BYh3",
	}
}
